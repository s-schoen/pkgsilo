package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/openpgp"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/signingkey/repository"
)

// SigningKeyService manages signing keys. Changes are attributed to the given actor.
//
// A signing key that the actor may not read is reported like a missing one by every method. One that it may
// read, but not do the method's action to, is reported with authz.ErrDenied. Every signing key that it returns
// holds only the fields that the actor may read, and the ID, and never its private key.
type SigningKeyService interface {
	// Generate generates a new key with the given input and stores it, its private key sealed. It returns an
	// *authz.FieldsDeniedError, without generating anything, if the actor may not set any of the fields that the
	// input sets, and an error that wraps ErrInvalidUserID or ErrInvalidExpiry for a user ID or an expiry that the
	// key can't hold. Generating takes a few seconds. A new key that the actor may not read is returned with only
	// its ID.
	Generate(ctx context.Context, actor uuid.UUID, in GenerateInput) (SigningKey, error)
	// Import parses the armored private key of the input, decrypting it with the passphrase, and stores it as
	// imported, its private key sealed unencrypted and otherwise as it was given. The passphrase is used once and
	// never stored. It returns an *authz.FieldsDeniedError, without parsing anything, if the actor may not set any
	// of the fields that the input sets, and an *InvalidSigningKeyError for a key that can't sign repositories. An
	// expired key is imported, so that its expiry can be extended. A new key that the actor may not read is
	// returned with only its ID.
	Import(ctx context.Context, actor uuid.UUID, in ImportInput) (SigningKey, error)
	// Get returns the signing key with the given ID.
	Get(ctx context.Context, actor, id uuid.UUID) (SigningKey, error)
	// List returns the page of up to limit signing keys that skips the first offset, out of those that the actor
	// may read and that the filter keeps, ordered by creation time. Only the last page can be short.
	//
	// With a name, it keeps only the signing keys whose name the actor may read too, so that the filter never
	// matches a hidden name.
	List(
		ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
	) (pagination.Page[SigningKey], error)
	// Replace overwrites all fields of the signing key with the given ID that callers may change. It returns an
	// *authz.FieldsDeniedError, without writing anything, if the actor may not set any of the fields, even to
	// their current values.
	Replace(ctx context.Context, actor, id uuid.UUID, in SigningKeyReplacement) (SigningKey, error)
	// Patch overwrites the fields that the patch sets of the signing key with the given ID, and keeps the others,
	// even if they change concurrently. It returns an *authz.FieldsDeniedError, without writing anything, if the
	// actor may not set any of the fields that the patch sets. A patch that sets no field writes nothing, so that
	// the signing key is returned as it is.
	Patch(ctx context.Context, actor, id uuid.UUID, patch SigningKeyPatch) (SigningKey, error)
	// Delete removes the signing key with the given ID, its private key included. This can't be undone.
	Delete(ctx context.Context, actor, id uuid.UUID) error
	// Export returns the armored private key of the signing key with the given ID, unprotected by any passphrase,
	// as gpg --import reads it. It's the only method that reveals a private key, and it logs every export at warn
	// level, the only record of it. The caller should clear the returned bytes once they're written.
	Export(ctx context.Context, actor, id uuid.UUID) ([]byte, error)
}

type signingKeyService struct {
	repo       repository.Repository
	keys       Keys
	box        SecretBox
	authorizer authz.Authorizer
	logger     *slog.Logger
	now        func() time.Time
}

// NewSigningKeyService returns a SigningKeyService that stores signing keys in repo, generates and parses them
// with keys, seals their private keys with box, and asks authorizer what an actor may do. It logs generated,
// imported, exported and deleted keys to logger, with the actor and the fingerprint.
func NewSigningKeyService(
	repo repository.Repository, keys Keys, box SecretBox, authorizer authz.Authorizer, logger *slog.Logger,
) SigningKeyService {
	return newSigningKeyService(repo, keys, box, authorizer, logger, time.Now)
}

func newSigningKeyService(
	repo repository.Repository, keys Keys, box SecretBox, authorizer authz.Authorizer, logger *slog.Logger,
	now func() time.Time,
) *signingKeyService {
	return &signingKeyService{repo: repo, keys: keys, box: box, authorizer: authorizer, logger: logger, now: now}
}

// CheckSecret checks that every private key in repo is sealed under the secret of box, for the start of the
// application: one sealed under another secret can't be opened. It returns ErrSecretChanged otherwise. It runs
// without an actor, since no request asks for it.
func CheckSecret(ctx context.Context, repo repository.Repository, box SecretBox) error {
	ids, err := repo.ListSecretIDs(ctx)
	if err != nil {
		return fmt.Errorf("check signing key secret: %w", err)
	}
	if slices.ContainsFunc(ids, func(id string) bool { return id != box.ID() }) {
		return ErrSecretChanged
	}

	return nil
}

func (s *signingKeyService) Generate(ctx context.Context, actor uuid.UUID, in GenerateInput) (SigningKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", err)
	}

	id := uuid.NewV4()
	// A generation that leaves out the description or the expiry sets only the other fields, so only those are
	// checked.
	if err := actions.CreateFields().Only(authz.SetFields(in)...).Check(decider, toResource(id)); err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, toResource(id))
	if err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", err)
	}

	params := openpgp.GenerateParams{Name: in.UserID.Name, ExpiresAt: in.ExpiresAt}
	if in.UserID.Email != nil {
		params.Email = *in.UserID.Email
	}
	key, err := s.keys.Generate(ctx, params)
	if err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", translateKeyError(err))
	}

	var description string
	if in.Description != nil {
		description = *in.Description
	}
	rec, err := s.newRecord(ctx, id, key)
	if err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", err)
	}
	now := s.now()
	rec.Name, rec.Description, rec.Origin = in.Name, description, OriginGenerated
	rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt, rec.UpdatedAt = actor, actor, now, now

	rec, err = s.repo.Insert(ctx, rec)
	if err != nil {
		return SigningKey{}, fmt.Errorf("generate signing key: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "generated signing key", logAttrs(actor, rec)...)

	return toSigningKey.Map(rec, access), nil
}

func (s *signingKeyService) Import(ctx context.Context, actor uuid.UUID, in ImportInput) (SigningKey, error) {
	// The passphrase lives no longer than the import.
	defer clear(in.Passphrase)

	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", err)
	}

	id := uuid.NewV4()
	// An import that leaves out the description sets only the name, so only that is checked.
	fields := authz.SetFields(importFields{Name: in.Name, Description: in.Description})
	if err := actions.CreateFields().Only(fields...).Check(decider, toResource(id)); err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, toResource(id))
	if err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", err)
	}

	key, err := s.keys.Parse(ctx, in.PrivateKey, in.Passphrase)
	if err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", translateKeyError(err))
	}

	var description string
	if in.Description != nil {
		description = *in.Description
	}
	rec, err := s.newRecord(ctx, id, key)
	if err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", err)
	}
	now := s.now()
	rec.Name, rec.Description, rec.Origin = in.Name, description, OriginImported
	rec.CreatedBy, rec.UpdatedBy, rec.CreatedAt, rec.UpdatedAt = actor, actor, now, now

	rec, err = s.repo.Insert(ctx, rec)
	if err != nil {
		return SigningKey{}, fmt.Errorf("import signing key: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "imported signing key", logAttrs(actor, rec)...)

	return toSigningKey.Map(rec, access), nil
}

func (s *signingKeyService) Get(ctx context.Context, actor, id uuid.UUID) (SigningKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return SigningKey{}, fmt.Errorf("get signing key: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return SigningKey{}, fmt.Errorf("get signing key: %w", err)
	}

	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return SigningKey{}, fmt.Errorf("get signing key: %w", err)
	}

	return toSigningKey.Map(rec, access), nil
}

func (s *signingKeyService) List(
	ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
) (pagination.Page[SigningKey], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[SigningKey]{}, fmt.Errorf("list signing keys: %w", err)
	}

	readable, err := s.listReadable(ctx, decider, filter)
	if err != nil {
		return pagination.Page[SigningKey]{}, fmt.Errorf("list signing keys: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	keys := make([]SigningKey, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.Access(decider, toResource(rec.ID))
		if err != nil {
			return pagination.Page[SigningKey]{}, fmt.Errorf("list signing keys: %w", err)
		}
		keys[i] = toSigningKey.Map(rec, access)
	}

	return pagination.Page[SigningKey]{Items: keys, HasMore: page.HasMore}, nil
}

func (s *signingKeyService) Replace(
	ctx context.Context, actor, id uuid.UUID, in SigningKeyReplacement,
) (SigningKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", err)
	}

	if _, err := s.getReadable(ctx, decider, id); err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", err)
	}

	// Replacing sets every field, so each one is checked, even if its value doesn't change.
	if err := actions.UpdateFields().Check(decider, toResource(id)); err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", err)
	}

	rec, err := s.repo.Update(ctx, repository.Update{
		ID:          id,
		Name:        in.Name,
		Description: in.Description,
		UpdatedBy:   actor,
		UpdatedAt:   s.now(),
	})
	if err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", translateError(err))
	}

	return toSigningKey.Map(rec, access), nil
}

func (s *signingKeyService) Patch(
	ctx context.Context, actor, id uuid.UUID, patch SigningKeyPatch,
) (SigningKey, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", err)
	}

	// Patching sets only the fields in the patch, so only those are checked.
	if err := actions.UpdateFields().Only(authz.SetFields(patch)...).Check(decider, toResource(id)); err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", err)
	}

	if len(authz.SetFields(patch)) == 0 {
		return toSigningKey.Map(rec, access), nil
	}

	rec, err = s.repo.Patch(ctx, repository.Patch{
		ID:          id,
		Name:        patch.Name,
		Description: patch.Description,
		UpdatedBy:   actor,
		UpdatedAt:   s.now(),
	})
	if err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", translateError(err))
	}

	return toSigningKey.Map(rec, access), nil
}

func (s *signingKeyService) Delete(ctx context.Context, actor, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete signing key: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return fmt.Errorf("delete signing key: %w", err)
	}

	can, err := decider.Can(actions.Delete(), toResource(id))
	if err != nil {
		return fmt.Errorf("delete signing key: check action: %w", err)
	}
	if !can {
		return fmt.Errorf("delete signing key: %w", authz.ErrDenied)
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete signing key: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "deleted signing key", logAttrs(actor, rec)...)

	return nil
}

func (s *signingKeyService) Export(ctx context.Context, actor, id uuid.UUID) ([]byte, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("export signing key: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return nil, fmt.Errorf("export signing key: %w", err)
	}

	can, err := decider.Can(actionExport, toResource(id))
	if err != nil {
		return nil, fmt.Errorf("export signing key: check action: %w", err)
	}
	if !can {
		return nil, fmt.Errorf("export signing key: %w", authz.ErrDenied)
	}

	// The key was sealed with its row's ID as additional data, so a ciphertext from another row doesn't open.
	privateKey, err := s.box.Open(ctx, rec.SealedPrivateKey, id[:])
	if err != nil {
		return nil, fmt.Errorf("export signing key: open private key: %w", err)
	}
	// Nothing but this line records an export, so it's a warning that operators can alert on.
	s.logger.WarnContext(ctx, "exported signing key", logAttrs(actor, rec)...)

	return privateKey, nil
}

// newRecord returns the record of key under the ID: the fields that come from the key, and its private key
// sealed with the ID as additional data, so that the ciphertext opens in no other row.
func (s *signingKeyService) newRecord(ctx context.Context, id uuid.UUID, key *openpgp.Key) (repository.Record, error) {
	privateKey, err := key.PrivateKey()
	if err != nil {
		return repository.Record{}, fmt.Errorf("serialize private key: %w", err)
	}
	// The plaintext lives no longer than it takes to seal it.
	defer clear(privateKey)
	publicKey, err := key.PublicKey()
	if err != nil {
		return repository.Record{}, fmt.Errorf("serialize public key: %w", err)
	}

	return repository.Record{
		ID:               id,
		Fingerprint:      key.Fingerprint(),
		Algorithm:        key.Algorithm(),
		UserIDs:          key.UserIDs(),
		ExpiresAt:        key.ExpiresAt(),
		PublicKey:        string(publicKey),
		SealedPrivateKey: s.box.Seal(ctx, privateKey, id[:]),
		SecretID:         s.box.ID(),
	}, nil
}

// logAttrs returns the attributes of a log line about the key of rec that the actor changed: the fingerprint
// tells which key it was even after it's gone or renamed, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.Record) []any {
	return []any{
		"identity_id", actor.String(), "signing_key_id", rec.ID.String(), "fingerprint", rec.Fingerprint,
	}
}

// getReadable returns the record of the signing key with the given ID. It reports a signing key that the decider
// doesn't allow to read like a missing one, so that every endpoint hides it before checking anything else.
func (s *signingKeyService) getReadable(
	ctx context.Context, decider authz.Decider, id uuid.UUID,
) (repository.Record, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil {
		return repository.Record{}, translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(id))
	if err != nil {
		return repository.Record{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.Record{}, ErrSigningKeyNotFound
	}

	return rec, nil
}

// listReadable returns the records of the signing keys that the decider allows to read and that the filter
// keeps, ordered by creation time. It checks every signing key, so that the time it takes doesn't depend on
// where the hidden rows sit. With a name, it checks the name of every readable signing key too, and only then
// compares it, so that the time doesn't depend on whether the name exists either.
func (s *signingKeyService) listReadable(
	ctx context.Context, decider authz.Decider, filter ListFilter,
) ([]repository.Record, error) {
	recs, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("load signing keys: %w", err)
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, signingKeyResource)
	if err != nil {
		return nil, fmt.Errorf("check signing key reads: %w", err)
	}

	if filter.Name == nil {
		return readable, nil
	}

	// The filter compares the name, so the actor must be allowed to read it.
	readable, err = authz.Filter(ctx, decider, actionReadName, readable, signingKeyResource)
	if err != nil {
		return nil, fmt.Errorf("check signing key name reads: %w", err)
	}

	// Filtering ListAll's records keeps its order.
	return slices.DeleteFunc(readable, func(rec repository.Record) bool {
		return rec.Name != *filter.Name
	}), nil
}

// signingKeyResource returns the signing key of a record as a resource of decisions.
func signingKeyResource(rec repository.Record) authz.Resource {
	return toResource(rec.ID)
}

// toResource returns the signing key with the given ID as a resource of a decision. A signing key is a member of
// no group, has no owner, no parent and no attributes.
func toResource(id uuid.UUID) authz.Resource {
	return authz.Resource{Type: actions.Type(), ID: id}
}

// toSigningKey builds the signing key of a record, with its ID and the fields that the actor may read. Every
// other field stays hidden, and the sealed private key is never part of it.
var toSigningKey = authz.NewMapper[repository.Record, SigningKey](actions)
