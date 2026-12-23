package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/identity/repository"
)

// IdentityService manages identities. Changes are attributed to the given actor.
//
// Every identity that it returns holds only the fields that the actor may read, and the ID.
//
// Replace and Patch disable and enable an identity. Disabling ends every session of the identity in the same
// transaction, so that if that fails, the identity stays enabled. Its password, API keys and groups stay, and work
// again once it's enabled. Disabling a disabled identity keeps the time that it was disabled at.
type IdentityService interface {
	// Create stores a new identity with the given input. It returns an *authz.FieldsDeniedError, without
	// storing anything, if the actor may not set any of its fields. A new identity that the actor may not
	// read is returned with only its ID.
	Create(ctx context.Context, actor uuid.UUID, in IdentityInput) (Identity, error)
	// Get returns the identity with the given ID. An identity that the actor may not read is reported
	// like a missing one.
	Get(ctx context.Context, actor, id uuid.UUID) (Identity, error)
	// GetByUsername returns the identity with the given username. An identity that the actor may not read,
	// or whose username it may not read, is reported like a missing one.
	GetByUsername(ctx context.Context, actor uuid.UUID, username string) (Identity, error)
	// List returns the page of up to limit identities that skips the first offset, out of those that
	// the actor may read and that the filter keeps, ordered by creation time. Only the last page can be
	// short.
	//
	// With a username, it keeps only the identities whose username the actor may read too, so that the filter
	// never matches a hidden username.
	List(
		ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
	) (pagination.Page[Identity], error)
	// Replace overwrites all caller-set fields of the identity with the given ID. An identity that the
	// actor may not read is reported like a missing one. It returns an *authz.FieldsDeniedError, without
	// writing anything, if the actor may not set any of the fields, even to their current values.
	Replace(ctx context.Context, actor, id uuid.UUID, in IdentityReplacement) (Identity, error)
	// Patch overwrites the fields that the patch sets of the identity with the given ID, and keeps the
	// others, even if they change concurrently. An identity that the actor may not read is reported like a
	// missing one. It returns an *authz.FieldsDeniedError, without writing anything, if the actor may not
	// set any of the fields that the patch sets. A patch that sets no field writes nothing, so that the
	// identity is returned as it is.
	Patch(ctx context.Context, actor, id uuid.UUID, patch IdentityPatch) (Identity, error)
	// Delete removes the identity with the given ID. An identity that the actor may not read is reported
	// like a missing one, and one that it may read but not delete with authz.ErrDenied.
	Delete(ctx context.Context, actor, id uuid.UUID) error
}

// SessionTerminator ends the sessions of identities. The identity service owns it, so that it doesn't depend on
// the session feature, which implements it.
type SessionTerminator interface {
	// EndSessions ends every session of the identity. An identity without sessions is not an error.
	EndSessions(ctx context.Context, identityID uuid.UUID) error
}

type identityService struct {
	repo       repository.IdentityRepository
	tx         database.Transactor
	terminator SessionTerminator
	authorizer authz.Authorizer
	logger     *slog.Logger
	now        func() time.Time
}

// NewIdentityService returns an IdentityService that stores identities in repo, ends the sessions of an identity
// that's disabled with terminator, in one transaction of tx, and asks authorizer what an actor may do. It logs
// created, changed, disabled, enabled and deleted identities to logger, with the actor.
func NewIdentityService(
	repo repository.IdentityRepository, tx database.Transactor, terminator SessionTerminator,
	authorizer authz.Authorizer, logger *slog.Logger,
) IdentityService {
	return newIdentityService(repo, tx, terminator, authorizer, logger, time.Now)
}

func newIdentityService(
	repo repository.IdentityRepository, tx database.Transactor, terminator SessionTerminator,
	authorizer authz.Authorizer, logger *slog.Logger, now func() time.Time,
) *identityService {
	return &identityService{
		repo: repo, tx: tx, terminator: terminator, authorizer: authorizer, logger: logger, now: now,
	}
}

func (s *identityService) Create(ctx context.Context, actor uuid.UUID, in IdentityInput) (Identity, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Identity{}, fmt.Errorf("create identity: %w", err)
	}

	// A new identity is in no group yet.
	id := uuid.NewV4()
	resource := authz.Resource{Type: authz.IdentityType, ID: id}
	if err := actions.CreateFields().Check(decider, resource); err != nil {
		return Identity{}, fmt.Errorf("create identity: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, resource)
	if err != nil {
		return Identity{}, fmt.Errorf("create identity: %w", err)
	}

	now := s.now()
	rec, err := s.repo.Insert(ctx, repository.IdentityRecord{
		ID:          id,
		Username:    in.Username,
		DisplayName: in.DisplayName,
		CreatedBy:   actor,
		UpdatedBy:   actor,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return Identity{}, fmt.Errorf("create identity: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "created identity", logAttrs(actor, rec)...)

	return toIdentity(rec, access), nil
}

func (s *identityService) Get(ctx context.Context, actor, id uuid.UUID) (Identity, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity: %w", err)
	}

	rec, resource, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity: %w", err)
	}

	access, err := actions.Access(decider, resource)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity: %w", err)
	}

	return toIdentity(rec, access), nil
}

func (s *identityService) GetByUsername(ctx context.Context, actor uuid.UUID, username string) (Identity, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity by username: %w", err)
	}

	rec, err := s.repo.GetByUsername(ctx, username)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity by username: %w", translateError(err))
	}

	resource, err := s.checkReadable(ctx, decider, rec)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity by username: %w", err)
	}

	access, err := actions.Access(decider, resource)
	if err != nil {
		return Identity{}, fmt.Errorf("get identity by username: %w", err)
	}

	identity := toIdentity(rec, access)
	// Finding the identity would otherwise reveal the username that the actor may not read.
	if _, visible := identity.Username.Get(); !visible {
		return Identity{}, fmt.Errorf("get identity by username: %w", ErrIdentityNotFound)
	}

	return identity, nil
}

func (s *identityService) List(
	ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
) (pagination.Page[Identity], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Identity]{}, fmt.Errorf("list identities: %w", err)
	}

	readable, groups, err := s.listReadable(ctx, decider, filter)
	if err != nil {
		return pagination.Page[Identity]{}, fmt.Errorf("list identities: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	identities := make([]Identity, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.Access(decider, toResource(rec, groups))
		if err != nil {
			return pagination.Page[Identity]{}, fmt.Errorf("list identities: %w", err)
		}
		identities[i] = toIdentity(rec, access)
	}

	return pagination.Page[Identity]{Items: identities, HasMore: page.HasMore}, nil
}

func (s *identityService) Replace(
	ctx context.Context, actor, id uuid.UUID, in IdentityReplacement,
) (Identity, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Identity{}, fmt.Errorf("replace identity: %w", err)
	}

	_, resource, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Identity{}, fmt.Errorf("replace identity: %w", err)
	}

	// Replacing sets every field, so each one is checked, even if its value doesn't change.
	if err := actions.UpdateFields().Check(decider, resource); err != nil {
		return Identity{}, fmt.Errorf("replace identity: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, resource)
	if err != nil {
		return Identity{}, fmt.Errorf("replace identity: %w", err)
	}

	now := s.now()
	rec, err := s.write(ctx, actor, func(ctx context.Context) (repository.IdentityRecord, bool, error) {
		return s.repo.Update(ctx, repository.IdentityRecord{
			ID:          id,
			Username:    in.Username,
			DisplayName: in.DisplayName,
			DisabledAt:  disabledAt(in.Disabled, now),
			UpdatedBy:   actor,
			UpdatedAt:   now,
		})
	})
	if err != nil {
		return Identity{}, fmt.Errorf("replace identity: %w", err)
	}

	return toIdentity(rec, access), nil
}

func (s *identityService) Patch(ctx context.Context, actor, id uuid.UUID, patch IdentityPatch) (Identity, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Identity{}, fmt.Errorf("patch identity: %w", err)
	}

	rec, resource, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Identity{}, fmt.Errorf("patch identity: %w", err)
	}

	// Patching sets only the fields in the patch, so only those are checked.
	if err := actions.UpdateFields().Only(authz.SetFields(patch)...).Check(decider, resource); err != nil {
		return Identity{}, fmt.Errorf("patch identity: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, resource)
	if err != nil {
		return Identity{}, fmt.Errorf("patch identity: %w", err)
	}

	if len(authz.SetFields(patch)) == 0 {
		return toIdentity(rec, access), nil
	}

	now := s.now()
	change := repository.IdentityPatch{
		ID:          id,
		Username:    patch.Username,
		DisplayName: patch.DisplayName,
		UpdatedBy:   actor,
		UpdatedAt:   now,
	}
	if patch.Disabled != nil {
		change.DisabledAt = new(disabledAt(*patch.Disabled, now))
	}
	rec, err = s.write(ctx, actor, func(ctx context.Context) (repository.IdentityRecord, bool, error) {
		return s.repo.Patch(ctx, change)
	})
	if err != nil {
		return Identity{}, fmt.Errorf("patch identity: %w", err)
	}

	return toIdentity(rec, access), nil
}

func (s *identityService) Delete(ctx context.Context, actor, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}

	rec, resource, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}

	can, err := decider.Can(actions.Delete(), resource)
	if err != nil {
		return fmt.Errorf("delete identity: %w", err)
	}
	if !can {
		return fmt.Errorf("delete identity: %w", authz.ErrDenied)
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete identity: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "deleted identity", logAttrs(actor, rec)...)

	return nil
}

// write runs update, which writes an identity and returns it as stored and whether that disabled or enabled it, and
// ends the sessions of an identity that it disabled, in one transaction. A login at the same moment leaves no session
// behind: it locks the identity's row before it stores one. Once the change is committed, write logs that the actor
// changed the identity, and in a line of its own that they disabled or enabled it.
func (s *identityService) write(
	ctx context.Context, actor uuid.UUID,
	update func(ctx context.Context) (repository.IdentityRecord, bool, error),
) (repository.IdentityRecord, error) {
	var rec repository.IdentityRecord
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		stored, changed, err := update(ctx)
		if err != nil {
			return translateError(err)
		}
		rec = stored
		attrs := logAttrs(actor, stored)
		s.tx.AfterCommit(ctx, func(ctx context.Context) {
			s.logger.InfoContext(ctx, "changed identity", attrs...)
		})
		if !changed {
			return nil
		}

		if stored.DisabledAt == nil {
			s.tx.AfterCommit(ctx, func(ctx context.Context) {
				s.logger.InfoContext(ctx, "enabled identity", attrs...)
			})
			return nil
		}

		if err := s.terminator.EndSessions(ctx, stored.ID); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
		s.tx.AfterCommit(ctx, func(ctx context.Context) {
			s.logger.InfoContext(ctx, "disabled identity", attrs...)
		})
		return nil
	})
	if err != nil {
		return repository.IdentityRecord{}, err //nolint:wrapcheck // Wrapped by the caller.
	}

	return rec, nil
}

// logAttrs returns the attributes of a log line about the identity of rec that the actor changed: the username
// tells which identity it was even after it's gone or renamed, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.IdentityRecord) []any {
	return []any{
		"identity_id", actor.String(), "target_identity_id", rec.ID.String(), "username", rec.Username,
	}
}

// disabledAt returns the time that a write disables an identity at, now, or nil if it enables it.
func disabledAt(disabled bool, now time.Time) *time.Time {
	if !disabled {
		return nil
	}

	return &now
}

// getReadable returns the record of the identity with the given ID, and the identity as a resource of
// decisions. It reports an identity that the decider doesn't allow to read like a missing one, so that
// every endpoint hides it before checking anything else.
func (s *identityService) getReadable(
	ctx context.Context, decider authz.Decider, id uuid.UUID,
) (repository.IdentityRecord, authz.Resource, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil {
		return repository.IdentityRecord{}, authz.Resource{}, translateError(err)
	}

	resource, err := s.checkReadable(ctx, decider, rec)
	if err != nil {
		return repository.IdentityRecord{}, authz.Resource{}, err
	}

	return rec, resource, nil
}

// listReadable returns the records of the identities that the decider allows to read and that the filter keeps,
// ordered by creation time, and the groups of every identity. It checks every identity, so that the time it
// takes doesn't depend on where the hidden rows sit. With a username, it checks the username of every readable
// identity too, and only then compares it, so that the time doesn't depend on whether the username exists
// either.
func (s *identityService) listReadable(
	ctx context.Context, decider authz.Decider, filter ListFilter,
) ([]repository.IdentityRecord, map[uuid.UUID][]uuid.UUID, error) {
	recs, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("load identities: %w", err)
	}

	groups, err := s.groupsOf(ctx, recs)
	if err != nil {
		return nil, nil, err
	}
	resource := func(rec repository.IdentityRecord) authz.Resource {
		return toResource(rec, groups)
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, resource)
	if err != nil {
		return nil, nil, fmt.Errorf("check identity reads: %w", err)
	}

	if filter.Username == nil {
		return readable, groups, nil
	}

	// The filter compares the username, so the actor must be allowed to read it.
	readable, err = authz.Filter(ctx, decider, actionReadUsername, readable, resource)
	if err != nil {
		return nil, nil, fmt.Errorf("check identity username reads: %w", err)
	}

	// Filtering ListAll's records keeps its order.
	return slices.DeleteFunc(readable, func(rec repository.IdentityRecord) bool {
		return rec.Username != *filter.Username
	}), groups, nil
}

// checkReadable returns the identity of the record as a resource of decisions, or ErrIdentityNotFound if the
// decider doesn't allow to read it.
func (s *identityService) checkReadable(
	ctx context.Context, decider authz.Decider, rec repository.IdentityRecord,
) (authz.Resource, error) {
	groups, err := s.groupsOf(ctx, []repository.IdentityRecord{rec})
	if err != nil {
		return authz.Resource{}, err
	}

	resource := toResource(rec, groups)
	can, err := decider.Can(actions.Read(), resource)
	if err != nil {
		return authz.Resource{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return authz.Resource{}, ErrIdentityNotFound
	}

	return resource, nil
}

// groupsOf returns the groups of each of the given identities, loaded in one query.
func (s *identityService) groupsOf(
	ctx context.Context, recs []repository.IdentityRecord,
) (map[uuid.UUID][]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(recs))
	for i, rec := range recs {
		ids[i] = rec.ID
	}

	memberships, err := s.repo.ListMemberships(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("load groups: %w", err)
	}

	groups := make(map[uuid.UUID][]uuid.UUID, len(recs))
	for _, membership := range memberships {
		groups[membership.IdentityID] = append(groups[membership.IdentityID], membership.GroupID)
	}

	return groups, nil
}

// toResource returns the identity as a resource of a decision, with its groups out of the given ones.
func toResource(rec repository.IdentityRecord, groups map[uuid.UUID][]uuid.UUID) authz.Resource {
	return authz.Resource{Type: authz.IdentityType, ID: rec.ID, Groups: groups[rec.ID]}
}

// toIdentity builds the identity of a record, with its ID, the fields that the actor may read and the actions that
// it may do. Every other field stays hidden. By hand, since the record has no member for Disabled, which follows from
// DisabledAt.
func toIdentity(rec repository.IdentityRecord, access authz.Access) Identity {
	fields := access.Fields()

	return Identity{
		ID:             rec.ID,
		Username:       fields.Reveal("username", rec.Username),
		DisplayName:    fields.Reveal("displayName", rec.DisplayName),
		Disabled:       fields.Reveal("disabled", rec.DisabledAt != nil),
		DisabledAt:     fields.Reveal("disabledAt", rec.DisabledAt),
		CreatedBy:      fields.Reveal("createdBy", rec.CreatedBy),
		UpdatedBy:      fields.Reveal("updatedBy", rec.UpdatedBy),
		CreatedAt:      fields.Reveal("createdAt", rec.CreatedAt),
		UpdatedAt:      fields.Reveal("updatedAt", rec.UpdatedAt),
		AllowedActions: access.AllowedActions(),
	}
}
