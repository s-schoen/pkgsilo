// Package service implements the API key domain: the credentials that authenticate requests and the
// rules for managing them.
package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/apikey/repository"
)

const (
	// keyPrefix starts every key, so that a key can be told apart from other values, by secret
	// scanners too.
	keyPrefix = "psk_"
	// keySuffixLength is the number of characters of a key that are stored and shown. They leave at
	// least 236 of its random bits unknown.
	keySuffixLength = 4
	// lastUsedInterval is the least time between two writes of an API key's last use, so that busy
	// keys don't cause a write per request.
	lastUsedInterval = time.Minute
)

// APIKeyService manages API keys and authenticates their keys. Changes are attributed to the given
// actor.
//
// Every method but Authenticate first checks that the actor may read the API keys' identity, and reports
// one that it may not like a missing one, with ErrIdentityNotFound. An API key that the actor may not read
// is reported like a missing one too, with ErrAPIKeyNotFound. Every API key that they return holds only the
// fields that the actor may read, and the ID.
type APIKeyService interface {
	// Create stores a new API key of the identity with the given input and returns it with its key, which
	// is returned even if the actor may not read the API key, since it can't be retrieved later. A new API
	// key that the actor may not read is returned with only its ID and key. It returns an
	// *authz.FieldsDeniedError, without storing anything, if the actor may not set any of the fields that
	// the input sets. Leaving out the expiry needs no access to it.
	Create(ctx context.Context, actor, identityID uuid.UUID, in APIKeyInput) (CreatedAPIKey, error)
	// Get returns the API key with the given ID of the identity.
	Get(ctx context.Context, actor, identityID, id uuid.UUID) (APIKey, error)
	// List returns the page of up to limit API keys of the identity that skips the first offset, out of
	// those that the actor may read, ordered by creation time. Only the last page can be short.
	List(ctx context.Context, actor, identityID uuid.UUID, offset, limit int) (pagination.Page[APIKey], error)
	// Delete removes the API key with the given ID of the identity. Its key stops working at once. An API
	// key that the actor may read but not delete is reported with authz.ErrDenied.
	Delete(ctx context.Context, actor, identityID, id uuid.UUID) error
	// Authenticate returns the API key that the presented key belongs to and records its use. It
	// returns an error wrapping ErrMalformedKey, ErrUnknownKey or ErrExpiredKey if the key is not
	// accepted. Its errors never hold the key. It isn't authorized, since a request has no actor before
	// it's authenticated.
	Authenticate(ctx context.Context, key string) (AuthenticatedKey, error)
}

type apiKeyService struct {
	repo       repository.APIKeyRepository
	authorizer authz.Authorizer
	owners     authz.OwnerLoader
	pepper     []byte
	logger     *slog.Logger
	now        func() time.Time
}

// NewAPIKeyService returns an APIKeyService that stores API keys in repo, with their keys hashed under
// the secret pepper, asks authorizer what an actor may do, and loads the identities that own API keys with
// owners. It logs created and deleted API keys to logger, with the actor and the owner, but never a key or its hash.
func NewAPIKeyService(
	repo repository.APIKeyRepository, authorizer authz.Authorizer, owners authz.OwnerLoader, pepper []byte,
	logger *slog.Logger,
) APIKeyService {
	return newAPIKeyService(repo, authorizer, owners, pepper, logger, time.Now)
}

func newAPIKeyService(
	repo repository.APIKeyRepository, authorizer authz.Authorizer, owners authz.OwnerLoader, pepper []byte,
	logger *slog.Logger, now func() time.Time,
) *apiKeyService {
	return &apiKeyService{
		repo: repo, authorizer: authorizer, owners: owners, pepper: pepper, logger: logger, now: now,
	}
}

func (s *apiKeyService) Create(
	ctx context.Context, actor, identityID uuid.UUID, in APIKeyInput,
) (CreatedAPIKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return CreatedAPIKey{}, fmt.Errorf("create api key: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return CreatedAPIKey{}, fmt.Errorf("create api key: %w", translateError(err))
	}

	resource := actions.NewResource(owner)
	if err := actions.CreateFields().Only(authz.SetFields(in)...).Check(decider, resource); err != nil {
		return CreatedAPIKey{}, fmt.Errorf("create api key: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded, and
	// lose the key that the caller couldn't retrieve again.
	access, err := actions.AccessIf(decider, resource)
	if err != nil {
		return CreatedAPIKey{}, fmt.Errorf("create api key: %w", err)
	}

	key := generateKey()
	rec, err := s.repo.Insert(ctx, repository.APIKeyRecord{
		ID:         resource.ID,
		IdentityID: identityID,
		Name:       in.Name,
		KeyHash:    s.hash(key),
		KeySuffix:  key[len(key)-keySuffixLength:],
		ExpiresAt:  in.ExpiresAt,
		CreatedBy:  actor,
		CreatedAt:  s.now(),
	})
	if err != nil {
		return CreatedAPIKey{}, fmt.Errorf("create api key: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "created api key", logAttrs(actor, rec)...)

	return CreatedAPIKey{APIKey: toAPIKey.Map(rec, access), Key: key}, nil
}

func (s *apiKeyService) Get(ctx context.Context, actor, identityID, id uuid.UUID) (APIKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return APIKey{}, fmt.Errorf("get api key: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return APIKey{}, fmt.Errorf("get api key: %w", translateError(err))
	}

	rec, err := s.getReadable(ctx, decider, owner, id)
	if err != nil {
		return APIKey{}, fmt.Errorf("get api key: %w", err)
	}

	access, err := actions.Access(decider, toResource(id, owner))
	if err != nil {
		return APIKey{}, fmt.Errorf("get api key: %w", err)
	}

	return toAPIKey.Map(rec, access), nil
}

func (s *apiKeyService) List(
	ctx context.Context, actor, identityID uuid.UUID, offset, limit int,
) (pagination.Page[APIKey], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[APIKey]{}, fmt.Errorf("list api keys: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return pagination.Page[APIKey]{}, fmt.Errorf("list api keys: %w", translateError(err))
	}

	recs, err := s.repo.ListAll(ctx, identityID)
	if err != nil {
		return pagination.Page[APIKey]{}, fmt.Errorf("list api keys: %w", err)
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, func(rec repository.APIKeyRecord) authz.Resource {
		return toResource(rec.ID, owner)
	})
	if err != nil {
		return pagination.Page[APIKey]{}, fmt.Errorf("list api keys: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	keys := make([]APIKey, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.Access(decider, toResource(rec.ID, owner))
		if err != nil {
			return pagination.Page[APIKey]{}, fmt.Errorf("list api keys: %w", err)
		}
		keys[i] = toAPIKey.Map(rec, access)
	}

	return pagination.Page[APIKey]{Items: keys, HasMore: page.HasMore}, nil
}

func (s *apiKeyService) Delete(ctx context.Context, actor, identityID, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}

	owner, err := s.owners.ReadableOwner(ctx, decider, identityID)
	if err != nil {
		return fmt.Errorf("delete api key: %w", translateError(err))
	}

	rec, err := s.getReadable(ctx, decider, owner, id)
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}

	can, err := decider.Can(actions.Delete(), toResource(id, owner))
	if err != nil {
		return fmt.Errorf("delete api key: check action: %w", err)
	}
	if !can {
		return fmt.Errorf("delete api key: %w", authz.ErrDenied)
	}

	if err := s.repo.Delete(ctx, identityID, id); err != nil {
		return fmt.Errorf("delete api key: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "deleted api key", logAttrs(actor, rec)...)

	return nil
}

// logAttrs returns the attributes of a log line about the API key of rec that the actor changed: the name tells
// which key it was even after it's gone. Its ID isn't named api_key_id, which is the key that authenticated the
// request.
func logAttrs(actor uuid.UUID, rec repository.APIKeyRecord) []any {
	return []any{
		"identity_id", actor.String(), "target_identity_id", rec.IdentityID.String(),
		"target_api_key_id", rec.ID.String(), "name", rec.Name,
	}
}

func (s *apiKeyService) Authenticate(ctx context.Context, key string) (AuthenticatedKey, error) {
	if !strings.HasPrefix(key, keyPrefix) {
		return AuthenticatedKey{}, ErrMalformedKey
	}

	rec, err := s.repo.GetByHash(ctx, s.hash(key))
	if errors.Is(err, repository.ErrNotFound) {
		return AuthenticatedKey{}, ErrUnknownKey
	}
	if err != nil {
		return AuthenticatedKey{}, fmt.Errorf("authenticate api key: %w", err)
	}

	now := s.now()
	if rec.ExpiresAt != nil && !now.Before(*rec.ExpiresAt) {
		return AuthenticatedKey{}, fmt.Errorf("api key %s: %w", rec.ID, ErrExpiredKey)
	}
	if rec.IdentityDisabled {
		return AuthenticatedKey{}, fmt.Errorf("api key %s of identity %s: %w", rec.ID, rec.IdentityID, ErrDisabledIdentity)
	}

	if rec.LastUsedAt == nil || now.Sub(*rec.LastUsedAt) >= lastUsedInterval {
		if err := s.repo.UpdateLastUsed(ctx, rec.ID, now); err != nil {
			return AuthenticatedKey{}, fmt.Errorf("authenticate api key: %w", err)
		}
	}

	return AuthenticatedKey{ID: rec.ID, IdentityID: rec.IdentityID}, nil
}

// getReadable returns the record of the API key with the given ID of the owner. It reports an API key that
// the decider doesn't allow to read like a missing one.
func (s *apiKeyService) getReadable(
	ctx context.Context, decider authz.Decider, owner *authz.Owner, id uuid.UUID,
) (repository.APIKeyRecord, error) {
	rec, err := s.repo.Get(ctx, owner.ID, id)
	if err != nil {
		return repository.APIKeyRecord{}, translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(id, owner))
	if err != nil {
		return repository.APIKeyRecord{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.APIKeyRecord{}, ErrAPIKeyNotFound
	}

	return rec, nil
}

// toResource returns the API key with the given ID of the owner as a resource of a decision.
func toResource(id uuid.UUID, owner *authz.Owner) authz.Resource {
	return authz.Resource{Type: actions.Type(), ID: id, Owner: owner}
}

// hash returns the keyed hash of key that's stored and looked up. It's deterministic, so that a key
// can be found by it, which is safe without a slow password hash because keys can't be guessed.
func (s *apiKeyService) hash(key string) []byte {
	mac := hmac.New(sha256.New, s.pepper)
	// A hash's Write never returns an error.
	_, _ = mac.Write([]byte(key))

	return mac.Sum(nil)
}

// generateKey returns a new key: the prefix and at least 256 random bits, since rand.Text holds at
// least 128. Unlike encoded random bytes of that size, every character of it is equally random, which
// matters for the suffix that identifies the key.
func generateKey() string {
	return keyPrefix + rand.Text() + rand.Text()
}

// toAPIKey builds the API key of a record, with its ID and the fields that the actor may read. Every other
// field stays hidden.
var toAPIKey = authz.NewMapper[repository.APIKeyRecord, APIKey](actions)
