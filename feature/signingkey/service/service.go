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
	//
	// A new expiry re-issues the key's self-signatures under the same fingerprint, so that clients need the
	// refreshed public key, and is stored with the resealed private key and the new public key in the same write.
	// It returns an error that wraps ErrInvalidExpiry for a new expiry that isn't in the future, and one that wraps
	// ErrExpiryUnchangeable for a key whose primary key holds no secret material, without writing anything. The
	// current expiry, even a past one, re-issues nothing.
	Replace(ctx context.Context, actor, id uuid.UUID, in SigningKeyReplacement) (SigningKey, error)
	// Patch overwrites the fields that the patch sets of the signing key with the given ID, and keeps the others,
	// even if they change concurrently. It returns an *authz.FieldsDeniedError, without writing anything, if the
	// actor may not set any of the fields that the patch sets. A patch that sets no field writes nothing, so that
	// the signing key is returned as it is. It changes the expiry like Replace.
	Patch(ctx context.Context, actor, id uuid.UUID, patch SigningKeyPatch) (SigningKey, error)
	// Delete removes the signing key with the given ID, its private key included. This can't be undone. It
	// returns ErrSigningKeyInUse, without removing it, while a repository links it.
	Delete(ctx context.Context, actor, id uuid.UUID) error
	// Export returns the armored private key of the signing key with the given ID, unprotected by any passphrase,
	// as gpg --import reads it. It's the only method that reveals a private key, and it logs every export at warn
	// level, the only record of it.
	Export(ctx context.Context, actor, id uuid.UUID) ([]byte, error)
	// CheckUse checks that the actor may make a repository trust the signing key with the given ID, for the
	// features that link one, such as the repositories: that it may read the key, else ErrSigningKeyNotFound,
	// that it may use it, else authz.ErrDenied, and that the key hasn't expired, else ErrSigningKeyExpired.
	CheckUse(ctx context.Context, actor, id uuid.UUID) error
	// Sign signs message with the signing key with the given ID, clearsigned and detached, both with SHA-512, for
	// the features that sign with the key that a repository links, such as the indexes. It checks what CheckUse
	// checks, with its errors, and returns ErrSigningKeyExpired for a key that can't sign anymore. No route or tool
	// calls it, so that no actor can make pkgsilo sign what it chooses.
	Sign(ctx context.Context, actor, id uuid.UUID, message []byte) (Signature, error)
}

type signingKeyService struct {
	repo       repository.Repository
	keys       Keys
	box        SecretBox
	authorizer authz.Authorizer
	logger     *slog.Logger
	now        func() time.Time
}

// NewSigningKeyService returns a SigningKeyService that stores signing keys in repo, generates, parses and changes
// them with keys, seals their private keys with box, and asks authorizer what an actor may do. It logs generated,
// imported, exported, changed and deleted keys to logger, with the actor and the fingerprint.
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

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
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

	var key *repository.KeyMaterial
	if !sameExpiry(rec.ExpiresAt, in.ExpiresAt) {
		if key, err = s.changeExpiry(ctx, rec, in.ExpiresAt); err != nil {
			return SigningKey{}, fmt.Errorf("replace signing key: %w", err)
		}
	}

	written, err := s.repo.Update(ctx, repository.Update{
		ID:          id,
		Name:        in.Name,
		Description: in.Description,
		Key:         key,
		UpdatedBy:   actor,
		UpdatedAt:   s.now(),
	})
	if err != nil {
		return SigningKey{}, fmt.Errorf("replace signing key: %w", translateError(err))
	}
	s.logChange(ctx, actor, written)
	s.logExpiryChange(ctx, actor, written.Record, key)

	return toSigningKey.Map(written.Record, access), nil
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

	var key *repository.KeyMaterial
	if patch.ExpiresAt != nil && !sameExpiry(rec.ExpiresAt, *patch.ExpiresAt) {
		if key, err = s.changeExpiry(ctx, rec, *patch.ExpiresAt); err != nil {
			return SigningKey{}, fmt.Errorf("patch signing key: %w", err)
		}
	}

	written, err := s.repo.Patch(ctx, repository.Patch{
		ID:          id,
		Name:        patch.Name,
		Description: patch.Description,
		Key:         key,
		UpdatedBy:   actor,
		UpdatedAt:   s.now(),
	})
	if err != nil {
		return SigningKey{}, fmt.Errorf("patch signing key: %w", translateError(err))
	}
	s.logChange(ctx, actor, written)
	s.logExpiryChange(ctx, actor, written.Record, key)

	return toSigningKey.Map(written.Record, access), nil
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

func (s *signingKeyService) CheckUse(ctx context.Context, actor, id uuid.UUID) error {
	if _, err := s.usable(ctx, actor, id); err != nil {
		return fmt.Errorf("check signing key use: %w", err)
	}

	return nil
}

func (s *signingKeyService) Sign(ctx context.Context, actor, id uuid.UUID, message []byte) (Signature, error) {
	rec, err := s.usable(ctx, actor, id)
	if err != nil {
		return Signature{}, fmt.Errorf("sign: %w", err)
	}

	// The key was sealed with its row's ID as additional data, so a ciphertext from another row doesn't open.
	privateKey, err := s.box.Open(ctx, rec.SealedPrivateKey, rec.ID[:])
	if err != nil {
		return Signature{}, fmt.Errorf("sign: open private key: %w", err)
	}
	// The plaintext lives no longer than it takes to parse it.
	defer clear(privateKey)
	// The key was valid when it was stored, so an error here is no answer for the caller, even one about the key.
	key, err := s.keys.Parse(ctx, privateKey, nil)
	if err != nil {
		return Signature{}, fmt.Errorf("sign: parse private key: %w", err)
	}

	clearsigned, err := s.keys.Clearsign(ctx, key, message)
	if err != nil {
		return Signature{}, fmt.Errorf("sign: clearsign: %w", translateSignError(err))
	}
	detached, err := s.keys.DetachSign(ctx, key, message)
	if err != nil {
		return Signature{}, fmt.Errorf("sign: detach sign: %w", translateSignError(err))
	}

	return Signature{
		Clearsigned: clearsigned, Detached: detached, Fingerprint: rec.Fingerprint, PublicKey: []byte(rec.PublicKey),
	}, nil
}

// usable returns the record of the signing key with the given ID if the actor may make a repository trust it:
// if it may read the key, else ErrSigningKeyNotFound, may use it, else authz.ErrDenied, and the key hasn't
// expired, else ErrSigningKeyExpired.
func (s *signingKeyService) usable(ctx context.Context, actor, id uuid.UUID) (repository.Record, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return repository.Record{}, fmt.Errorf("authorize: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return repository.Record{}, err
	}

	can, err := decider.Can(actionUse, toResource(id))
	if err != nil {
		return repository.Record{}, fmt.Errorf("check action: %w", err)
	}
	if !can {
		return repository.Record{}, authz.ErrDenied
	}

	// A key that expires right now can't sign anymore either.
	if rec.ExpiresAt != nil && !rec.ExpiresAt.After(s.now()) {
		return repository.Record{}, ErrSigningKeyExpired
	}

	return rec, nil
}

// newRecord returns the record of key under the ID: the fields that come from the key, and its key material.
func (s *signingKeyService) newRecord(ctx context.Context, id uuid.UUID, key *openpgp.Key) (repository.Record, error) {
	material, err := s.keyMaterial(ctx, id, key)
	if err != nil {
		return repository.Record{}, err
	}

	return repository.Record{
		ID:               id,
		Fingerprint:      key.Fingerprint(),
		Algorithm:        key.Algorithm(),
		UserIDs:          key.UserIDs(),
		ExpiresAt:        material.ExpiresAt,
		PublicKey:        material.PublicKey,
		SealedPrivateKey: material.SealedPrivateKey,
		SecretID:         material.SecretID,
	}, nil
}

// keyMaterial returns the key material of key in the row with the given ID: its expiry, its public key, and its
// private key sealed with the ID as additional data, so that the ciphertext opens in no other row.
func (s *signingKeyService) keyMaterial(
	ctx context.Context, id uuid.UUID, key *openpgp.Key,
) (repository.KeyMaterial, error) {
	privateKey, err := key.PrivateKey()
	if err != nil {
		return repository.KeyMaterial{}, fmt.Errorf("serialize private key: %w", err)
	}
	// The plaintext lives no longer than it takes to seal it.
	defer clear(privateKey)
	publicKey, err := key.PublicKey()
	if err != nil {
		return repository.KeyMaterial{}, fmt.Errorf("serialize public key: %w", err)
	}

	return repository.KeyMaterial{
		ExpiresAt:        key.ExpiresAt(),
		PublicKey:        string(publicKey),
		SealedPrivateKey: s.box.Seal(ctx, privateKey, id[:]),
		SecretID:         s.box.ID(),
	}, nil
}

// changeExpiry returns the key material of the key of rec with its expiry changed to expiresAt, nil for never: its
// private key opened, its self-signatures re-issued under the same fingerprint, and sealed again. It returns an
// error that wraps ErrInvalidExpiry for an expiry that isn't in the future, before opening anything, and one that
// wraps ErrExpiryUnchangeable for a key whose primary key holds no secret material.
func (s *signingKeyService) changeExpiry(
	ctx context.Context, rec repository.Record, expiresAt *time.Time,
) (*repository.KeyMaterial, error) {
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return nil, fmt.Errorf("%w: the expiry isn't in the future", ErrInvalidExpiry)
	}

	// The key was sealed with its row's ID as additional data, so a ciphertext from another row doesn't open.
	privateKey, err := s.box.Open(ctx, rec.SealedPrivateKey, rec.ID[:])
	if err != nil {
		return nil, fmt.Errorf("open private key: %w", err)
	}
	// The plaintext lives no longer than it takes to parse it.
	defer clear(privateKey)
	// The key was valid when it was stored, so an error here is no answer for the caller, even one about the key.
	key, err := s.keys.Parse(ctx, privateKey, nil)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	changed, err := s.keys.ChangeExpiry(ctx, key, expiresAt)
	if err != nil {
		return nil, fmt.Errorf("change expiry: %w", translateExpiryError(err))
	}

	material, err := s.keyMaterial(ctx, rec.ID, changed)
	if err != nil {
		return nil, err
	}

	return &material, nil
}

// sameExpiry reports whether the expiries a and b, nil for never, are the same to the second, the precision of a
// key's times.
func sameExpiry(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}

	return a.Unix() == b.Unix()
}

// logAttrs returns the attributes of a log line about the key of rec that the actor changed: the fingerprint
// tells which key it was even after it's gone or renamed, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.Record) []any {
	return []any{
		"identity_id", actor.String(), "signing_key_id", rec.ID.String(), "fingerprint", rec.Fingerprint,
	}
}

// logChange logs that the actor changed the written key, if the write replaced its name or description with another.
// It compares with what the write replaced, not with the record that the service read before, so that a concurrent
// change is never taken for the actor's. A changed expiry has a line of its own.
func (s *signingKeyService) logChange(ctx context.Context, actor uuid.UUID, written repository.Written) {
	if written.OldName == written.Name && written.OldDescription == written.Description {
		return
	}
	s.logger.InfoContext(ctx, "changed signing key", append(logAttrs(actor, written.Record), "name", written.Name)...)
}

// logExpiryChange logs that the actor changed the expiry of the key of rec to that of rec, in RFC 3339 or never,
// if key, the key material that the write changed, is set: the request log holds no bodies.
func (s *signingKeyService) logExpiryChange(
	ctx context.Context, actor uuid.UUID, rec repository.Record, key *repository.KeyMaterial,
) {
	if key == nil {
		return
	}
	expiresAt := "never"
	if rec.ExpiresAt != nil {
		expiresAt = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}
	s.logger.InfoContext(ctx, "changed signing key expiry", append(logAttrs(actor, rec), "expires_at", expiresAt)...)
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
