package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"pkgsilo/core/authz"
	"pkgsilo/core/pagination"
	"pkgsilo/feature/group/repository"
	identityservice "pkgsilo/feature/identity/service"
)

// GroupService manages groups and their members. Changes are attributed to the given actor.
//
// A group that the actor may not read is reported like a missing one by every method, its members' included.
// One that it may read, but not do the method's action to, is reported with authz.ErrDenied. Every group that
// it returns holds only the fields that the actor may read, and the ID.
type GroupService interface {
	// Create stores a new group with the given input. It returns an *authz.FieldsDeniedError, without
	// storing anything, if the actor may not set any of its fields. A new group that the actor may not
	// read is returned with only its ID.
	Create(ctx context.Context, actor uuid.UUID, in GroupInput) (Group, error)
	// Get returns the group with the given ID.
	Get(ctx context.Context, actor, id uuid.UUID) (Group, error)
	// List returns the page of up to limit groups that skips the first offset, out of those that the
	// actor may read and that the filter keeps, ordered by creation time. Only the last page can be short.
	//
	// With a name, it keeps only the groups whose name the actor may read too, so that the filter never matches a
	// hidden name.
	//
	// With a member, it keeps only the groups whose members the actor may read too, so that the filter
	// reveals no membership that the group's member list would hide. An identity that the actor may not
	// read, or that doesn't exist, is a member of no group.
	List(ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int) (pagination.Page[Group], error)
	// Replace overwrites all caller-set fields of the group with the given ID. It returns an
	// *authz.FieldsDeniedError, without writing anything, if the actor may not set any of the fields, even
	// to their current values.
	Replace(ctx context.Context, actor, id uuid.UUID, in GroupInput) (Group, error)
	// Patch overwrites the fields that the patch sets of the group with the given ID, and keeps the others,
	// even if they change concurrently. It returns an *authz.FieldsDeniedError, without writing anything, if
	// the actor may not set any of the fields that the patch sets. A patch that sets no field writes
	// nothing, so that the group is returned as it is.
	Patch(ctx context.Context, actor, id uuid.UUID, patch GroupPatch) (Group, error)
	// Delete removes the group with the given ID and its memberships.
	Delete(ctx context.Context, actor, id uuid.UUID) error
	// AddMember makes the identity a member of the group. Adding a member again changes nothing. An
	// identity that the actor may not read is reported like a missing one.
	AddMember(ctx context.Context, actor, groupID, identityID uuid.UUID) error
	// ListMembers returns the page of up to limit members of the group that skips the first offset,
	// ordered by when they were added. Reading the members of a group covers all of them, so it includes
	// identities that the actor may not read.
	ListMembers(ctx context.Context, actor, groupID uuid.UUID, offset, limit int) (pagination.Page[Member], error)
	// RemoveMember removes the identity from the members of the group. An identity that the actor may not
	// read is reported like one that isn't a member, so that it reveals neither whether the identity exists
	// nor its memberships.
	RemoveMember(ctx context.Context, actor, groupID, identityID uuid.UUID) error
}

type groupService struct {
	repo       repository.GroupRepository
	authorizer authz.Authorizer
	logger     *slog.Logger
	now        func() time.Time
}

// NewGroupService returns a GroupService that stores groups and their members in repo and asks authorizer
// what an actor may do. It logs created, changed and deleted groups, and added and removed members, to logger,
// with the actor.
func NewGroupService(
	repo repository.GroupRepository, authorizer authz.Authorizer, logger *slog.Logger,
) GroupService {
	return newGroupService(repo, authorizer, logger, time.Now)
}

func newGroupService(
	repo repository.GroupRepository, authorizer authz.Authorizer, logger *slog.Logger, now func() time.Time,
) *groupService {
	return &groupService{repo: repo, authorizer: authorizer, logger: logger, now: now}
}

func (s *groupService) Create(ctx context.Context, actor uuid.UUID, in GroupInput) (Group, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Group{}, fmt.Errorf("create group: %w", err)
	}

	id := uuid.NewV4()
	if err := actions.CreateFields().Check(decider, toResource(id)); err != nil {
		return Group{}, fmt.Errorf("create group: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.AccessIf(decider, toResource(id))
	if err != nil {
		return Group{}, fmt.Errorf("create group: %w", err)
	}

	now := s.now()
	rec, err := s.repo.Insert(ctx, repository.GroupRecord{
		ID:        id,
		Name:      in.Name,
		CreatedBy: actor,
		UpdatedBy: actor,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return Group{}, fmt.Errorf("create group: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "created group", logAttrs(actor, rec)...)

	return toGroup.Map(rec, access), nil
}

func (s *groupService) Get(ctx context.Context, actor, id uuid.UUID) (Group, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Group{}, fmt.Errorf("get group: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Group{}, fmt.Errorf("get group: %w", err)
	}

	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return Group{}, fmt.Errorf("get group: %w", err)
	}

	return toGroup.Map(rec, access), nil
}

func (s *groupService) List(
	ctx context.Context, actor uuid.UUID, filter ListFilter, offset, limit int,
) (pagination.Page[Group], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Group]{}, fmt.Errorf("list groups: %w", err)
	}

	readable, err := s.listReadable(ctx, decider, filter)
	if err != nil {
		return pagination.Page[Group]{}, fmt.Errorf("list groups: %w", err)
	}

	// Only the fields of the rows on the page are checked.
	page := pagination.FromAll(readable, offset, limit)
	groups := make([]Group, len(page.Items))
	for i, rec := range page.Items {
		access, err := actions.Access(decider, toResource(rec.ID))
		if err != nil {
			return pagination.Page[Group]{}, fmt.Errorf("list groups: %w", err)
		}
		groups[i] = toGroup.Map(rec, access)
	}

	return pagination.Page[Group]{Items: groups, HasMore: page.HasMore}, nil
}

func (s *groupService) Replace(ctx context.Context, actor, id uuid.UUID, in GroupInput) (Group, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Group{}, fmt.Errorf("replace group: %w", err)
	}

	if _, err := s.getReadable(ctx, decider, id); err != nil {
		return Group{}, fmt.Errorf("replace group: %w", err)
	}

	// Replacing sets every field, so each one is checked, even if its value doesn't change.
	if err := actions.UpdateFields().Check(decider, toResource(id)); err != nil {
		return Group{}, fmt.Errorf("replace group: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return Group{}, fmt.Errorf("replace group: %w", err)
	}

	rec, err := s.repo.Update(ctx, repository.GroupRecord{
		ID:        id,
		Name:      in.Name,
		UpdatedBy: actor,
		UpdatedAt: s.now(),
	})
	if err != nil {
		return Group{}, fmt.Errorf("replace group: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "changed group", logAttrs(actor, rec)...)

	return toGroup.Map(rec, access), nil
}

func (s *groupService) Patch(ctx context.Context, actor, id uuid.UUID, patch GroupPatch) (Group, error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return Group{}, fmt.Errorf("patch group: %w", err)
	}

	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return Group{}, fmt.Errorf("patch group: %w", err)
	}

	// Patching sets only the fields in the patch, so only those are checked.
	if err := actions.UpdateFields().Only(authz.SetFields(patch)...).Check(decider, toResource(id)); err != nil {
		return Group{}, fmt.Errorf("patch group: %w", err)
	}

	// Checked before writing, so that a failed decision can't fail a request whose write succeeded.
	access, err := actions.Access(decider, toResource(id))
	if err != nil {
		return Group{}, fmt.Errorf("patch group: %w", err)
	}

	if len(authz.SetFields(patch)) == 0 {
		return toGroup.Map(rec, access), nil
	}

	rec, err = s.repo.Patch(ctx, repository.GroupPatch{
		ID:        id,
		Name:      patch.Name,
		UpdatedBy: actor,
		UpdatedAt: s.now(),
	})
	if err != nil {
		return Group{}, fmt.Errorf("patch group: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "changed group", logAttrs(actor, rec)...)

	return toGroup.Map(rec, access), nil
}

func (s *groupService) Delete(ctx context.Context, actor, id uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("delete group: %w", err)
	}

	rec, err := s.checkAction(ctx, decider, id, actions.Delete())
	if err != nil {
		return fmt.Errorf("delete group: %w", err)
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete group: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "deleted group", logAttrs(actor, rec)...)

	return nil
}

func (s *groupService) AddMember(ctx context.Context, actor, groupID, identityID uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("add group member: %w", err)
	}

	// The action on the group comes before the identity, so that an actor who may not add members learns
	// nothing about the identity.
	group, err := s.checkAction(ctx, decider, groupID, actionAddMember)
	if err != nil {
		return fmt.Errorf("add group member: %w", err)
	}

	if err := s.checkIdentityReadable(ctx, decider, identityID, ErrIdentityNotFound); err != nil {
		return fmt.Errorf("add group member: %w", err)
	}

	added, err := s.repo.InsertMember(ctx, repository.MemberRecord{
		GroupID:    groupID,
		IdentityID: identityID,
		CreatedBy:  actor,
		CreatedAt:  s.now(),
	})
	if err != nil {
		return fmt.Errorf("add group member: %w", translateError(err))
	}
	if added {
		s.logger.InfoContext(ctx, "added group member",
			append(logAttrs(actor, group), "target_identity_id", identityID.String())...)
	}

	return nil
}

func (s *groupService) ListMembers(
	ctx context.Context, actor, groupID uuid.UUID, offset, limit int,
) (pagination.Page[Member], error) {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return pagination.Page[Member]{}, fmt.Errorf("list group members: %w", err)
	}

	if _, err := s.checkAction(ctx, decider, groupID, actionReadMembers); err != nil {
		return pagination.Page[Member]{}, fmt.Errorf("list group members: %w", err)
	}

	// One record more than requested reveals whether further members follow. The members have no rules
	// of their own, so the page can be cut out in the database.
	recs, err := s.repo.ListMembers(ctx, groupID, offset, limit+1)
	if err != nil {
		return pagination.Page[Member]{}, fmt.Errorf("list group members: %w", err)
	}

	members := make([]Member, len(recs))
	for i, rec := range recs {
		members[i] = toMember(rec)
	}

	return pagination.FromLookahead(members, limit), nil
}

func (s *groupService) RemoveMember(ctx context.Context, actor, groupID, identityID uuid.UUID) error {
	decider, err := s.authorizer.For(ctx, actor)
	if err != nil {
		return fmt.Errorf("remove group member: %w", err)
	}

	// Like adding, the action on the group comes before the identity.
	group, err := s.checkAction(ctx, decider, groupID, actionRemoveMember)
	if err != nil {
		return fmt.Errorf("remove group member: %w", err)
	}

	// A missing identity is a member of no group, which the delete reports.
	if err := s.checkIdentityReadable(ctx, decider, identityID, ErrMemberNotFound); err != nil {
		return fmt.Errorf("remove group member: %w", err)
	}

	if err := s.repo.DeleteMember(ctx, groupID, identityID); err != nil {
		return fmt.Errorf("remove group member: %w", translateError(err))
	}
	s.logger.InfoContext(ctx, "removed group member",
		append(logAttrs(actor, group), "target_identity_id", identityID.String())...)

	return nil
}

// logAttrs returns the attributes of a log line about the group of rec that the actor changed: the name tells
// which group it was even after it's gone or renamed, which the request log can't.
func logAttrs(actor uuid.UUID, rec repository.GroupRecord) []any {
	return []any{"identity_id", actor.String(), "group_id", rec.ID.String(), "name", rec.Name}
}

// getReadable returns the record of the group with the given ID. It reports a group that the decider
// doesn't allow to read like a missing one, so that every endpoint hides it before checking anything else.
func (s *groupService) getReadable(
	ctx context.Context, decider authz.Decider, id uuid.UUID,
) (repository.GroupRecord, error) {
	rec, err := s.repo.Get(ctx, id)
	if err != nil {
		return repository.GroupRecord{}, translateError(err)
	}

	can, err := decider.Can(actions.Read(), toResource(id))
	if err != nil {
		return repository.GroupRecord{}, fmt.Errorf("check read: %w", err)
	}
	if !can {
		return repository.GroupRecord{}, ErrGroupNotFound
	}

	return rec, nil
}

// checkAction checks that the decider allows the action on the group with the given ID, after reading it, and
// returns its record: a group that it doesn't allow to read is reported like a missing one, and a denied action with
// authz.ErrDenied.
func (s *groupService) checkAction(
	ctx context.Context, decider authz.Decider, id uuid.UUID, action authz.Action,
) (repository.GroupRecord, error) {
	rec, err := s.getReadable(ctx, decider, id)
	if err != nil {
		return repository.GroupRecord{}, err
	}

	can, err := decider.Can(action, toResource(id))
	if err != nil {
		return repository.GroupRecord{}, fmt.Errorf("check action: %w", err)
	}
	if !can {
		return repository.GroupRecord{}, authz.ErrDenied
	}

	return rec, nil
}

// checkIdentityReadable checks that the decider allows reading the identity with the given ID, with its
// groups, and reports one that it doesn't allow with missing, the error of a missing one. Whether the
// identity exists is left to the write that refers to it, which reports a missing identity with the same
// error.
func (s *groupService) checkIdentityReadable(
	ctx context.Context, decider authz.Decider, id uuid.UUID, missing error,
) error {
	_, can, err := s.readableIdentityGroups(ctx, decider, id)
	if err != nil {
		return err
	}
	if !can {
		return missing
	}

	return nil
}

// readableIdentityGroups returns the IDs of the groups that the identity with the given ID is a member of,
// and whether the decider allows reading the identity, with those groups. It returns no groups for an
// identity that it doesn't allow to read. An identity that doesn't exist is a member of no group.
func (s *groupService) readableIdentityGroups(
	ctx context.Context, decider authz.Decider, id uuid.UUID,
) ([]uuid.UUID, bool, error) {
	groups, err := s.repo.ListIdentityGroups(ctx, id)
	if err != nil {
		return nil, false, fmt.Errorf("load identity groups: %w", err)
	}

	can, err := decider.Can(identityservice.Actions().Read(),
		authz.Resource{Type: authz.IdentityType, ID: id, Groups: groups})
	if err != nil {
		return nil, false, fmt.Errorf("check identity read: %w", err)
	}
	if !can {
		return nil, false, nil
	}

	return groups, true, nil
}

// listReadable returns the records of the groups that the decider allows to read and that the filter
// keeps, ordered by creation time. It checks every group, so that the time it takes doesn't depend on where
// the hidden rows sit.
func (s *groupService) listReadable(
	ctx context.Context, decider authz.Decider, filter ListFilter,
) ([]repository.GroupRecord, error) {
	var memberOf []uuid.UUID
	if filter.Member != nil {
		groups, can, err := s.readableIdentityGroups(ctx, decider, *filter.Member)
		if err != nil {
			return nil, err
		}
		// Answering early reveals only that the actor may not read the identity, which reading it reveals
		// too.
		if !can {
			return nil, nil
		}
		memberOf = groups
	}

	recs, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("load groups: %w", err)
	}

	readable, err := authz.Filter(ctx, decider, actions.Read(), recs, groupResource)
	if err != nil {
		return nil, fmt.Errorf("check group reads: %w", err)
	}

	return keepMatching(ctx, decider, readable, filter, memberOf)
}

// keepMatching returns those of the readable groups that the filter keeps, in their order, where memberOf holds the
// IDs of the groups that the filter's member is in. With a name or a member, it checks the name or the members of
// every group, and only then compares them, so that the time it takes doesn't depend on whether the name exists or
// on how many groups the member is in.
func keepMatching(
	ctx context.Context, decider authz.Decider, readable []repository.GroupRecord, filter ListFilter,
	memberOf []uuid.UUID,
) ([]repository.GroupRecord, error) {
	var err error
	// The filter compares the name, so the actor must be allowed to read it.
	if filter.Name != nil {
		readable, err = authz.Filter(ctx, decider, actionReadName, readable, groupResource)
		if err != nil {
			return nil, fmt.Errorf("check group name reads: %w", err)
		}
	}

	// A membership is part of the group's member list, so the actor must be allowed to read that too.
	if filter.Member != nil {
		readable, err = authz.Filter(ctx, decider, actionReadMembers, readable, groupResource)
		if err != nil {
			return nil, fmt.Errorf("check group member reads: %w", err)
		}
	}

	return slices.DeleteFunc(readable, func(rec repository.GroupRecord) bool {
		return filter.Name != nil && rec.Name != *filter.Name ||
			filter.Member != nil && !slices.Contains(memberOf, rec.ID)
	}), nil
}

// groupResource returns the group of a record as a resource of decisions.
func groupResource(rec repository.GroupRecord) authz.Resource {
	return toResource(rec.ID)
}

// toResource returns the group with the given ID as a resource of a decision. A group is a member of no
// group.
func toResource(id uuid.UUID) authz.Resource {
	return authz.Resource{Type: authz.GroupType, ID: id}
}

// toGroup builds the group of a record, with its ID and the fields that the actor may read. Every other
// field stays hidden.
var toGroup = authz.NewMapper[repository.GroupRecord, Group](actions)

func toMember(rec repository.MemberRecord) Member {
	return Member{
		IdentityID: rec.IdentityID,
		CreatedBy:  rec.CreatedBy,
		CreatedAt:  rec.CreatedAt,
	}
}
