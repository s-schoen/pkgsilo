package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/jmoiron/sqlx"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
	"pkgsilo/core/database"
	grouprepo "pkgsilo/feature/group/repository"
	groupservice "pkgsilo/feature/group/service"
	identityservice "pkgsilo/feature/identity/service"
	policyrepo "pkgsilo/feature/policy/repository"
	policyservice "pkgsilo/feature/policy/service"
)

const (
	administratorsGroupName  = "administrators"
	administratorsPolicyName = "administrators"
)

// administratorsSource returns the source of the policy administrators, which grants the group everything. It names
// the group by its ID, so that it follows a renamed group.
func administratorsSource(groupID uuid.UUID) string {
	return fmt.Sprintf(`permit (principal in Group::%q, action, resource);`, groupID)
}

// isAdministratorsSource reports whether administratorsSource returns the source for any group, also one that is gone.
func isAdministratorsSource(source string) bool {
	_, afterQuote, _ := strings.Cut(source, `"`)
	id, _, _ := strings.Cut(afterQuote, `"`)
	groupID, err := uuid.Parse(id)

	return err == nil && source == administratorsSource(groupID)
}

// EditedPolicyError says that the policy administrators was edited, and that making an identity an administrator would
// replace it.
type EditedPolicyError struct {
	// Groups are the names of the groups that the policy names and that it would no longer name once it's replaced, so
	// that their members may lose rights.
	Groups []string
}

func (e *EditedPolicyError) Error() string {
	const edited = "the policy " + administratorsPolicyName + " was edited"
	if len(e.Groups) == 0 {
		return edited
	}

	return fmt.Sprintf("%s, and replacing it may take rights from the members of %s", edited, QuoteNames(e.Groups))
}

// QuoteNames returns the names quoted and separated by commas.
func QuoteNames(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}

	return strings.Join(quoted, ", ")
}

// CreatedAdministrator says what CreateAdministrator did besides creating the identity.
type CreatedAdministrator struct {
	// GroupName is the name of the group that the identity became a member of.
	GroupName string
	// ReplacedSource is the source that the policy administrators had before it was replaced, which nothing else
	// keeps, or nil if it wasn't replaced.
	ReplacedSource *string
	// ReplacedGroups are the names of the groups that only the replaced source named, whose members may have lost
	// rights.
	ReplacedGroups []string
}

// CheckAdministratorsPolicy returns an *EditedPolicyError if CreateAdministrator would replace an edited policy. The
// policy may still be edited afterwards: it only spares an operator from typing a password in vain.
func CheckAdministratorsPolicy(ctx context.Context, db *sqlx.DB) error {
	found, err := findAdministrators(ctx, newSystemGroupService(db), newSystemPolicyService(db))
	if err != nil {
		return err
	}

	return found.checkPolicy()
}

// CreateAdministrator is like CreateIdentity, and in the same transaction makes the identity a member of the group
// that the policy administrators grants everything.
//
// That is the group that the policy names, whatever the group is called, as long as the policy has its original source.
// If the policy is missing or names a group that is gone, it's created or replaced for the group named administrators,
// which is created if it's missing. A policy that was edited may grant rights to others, so it's only replaced like
// that if replaceEdited is true, and is otherwise an *EditedPolicyError.
//
// It returns an error wrapping groupservice.ErrGroupNameTaken or policyservice.ErrPolicyNameTaken, or the database's
// serialization failure, if another transaction changes the group or the policy at the same time. An error leaves
// nothing behind, so that the caller can try again.
//
// It logs the administrator to logger, with the group's ID, and with the source of the policy if it wrote that.
func CreateAdministrator(
	ctx context.Context, db *sqlx.DB, in identityservice.IdentityInput, password string, replaceEdited bool,
	logger *slog.Logger,
) (CreatedAdministrator, error) {
	// With a single snapshot, replacing a policy that was edited after it was read fails, instead of losing an edit that
	// ReplacedSource doesn't hold.
	tx, err := db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return CreatedAdministrator{}, fmt.Errorf("begin transaction: %w", err)
	}
	// Does nothing once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	identityID, err := createIdentity(ctx, tx, in, password)
	if err != nil {
		return CreatedAdministrator{}, err
	}

	groups, policies := newSystemGroupService(tx), newSystemPolicyService(tx)
	found, err := findAdministrators(ctx, groups, policies)
	if err != nil {
		return CreatedAdministrator{}, err
	}
	if !replaceEdited {
		if err := found.checkPolicy(); err != nil {
			return CreatedAdministrator{}, err
		}
	}
	group, err := ensureAdministrators(ctx, groups, policies, found)
	if err != nil {
		return CreatedAdministrator{}, err
	}
	if err := groups.AddMember(ctx, audit.SystemActor(), group.ID, identityID); err != nil {
		return CreatedAdministrator{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	if err := tx.Commit(); err != nil {
		return CreatedAdministrator{}, fmt.Errorf("commit transaction: %w", err)
	}
	// Without the group's name, which may hold characters that garble the terminal that the log goes to.
	attrs := append(systemLogAttrs(identityID), "username", in.Username, "group_id", group.ID.String())
	if found.granted == nil {
		attrs = append(attrs, "policy_source", administratorsSource(group.ID))
	}
	logger.InfoContext(ctx, "created administrator", attrs...)

	return found.created(group), nil
}

// administrators is what a database holds of the group and the policy administrators.
type administrators struct {
	// policy is the policy named administrators, or nil if it's missing.
	policy *policyservice.Policy
	// edited reports whether the policy has another source than the one that pkgsilo gave it.
	edited bool
	// granted is the group that the policy grants everything, or nil if the policy is missing, was edited, or names a
	// group that is gone.
	granted *groupservice.Group
	// named is the group named administrators, or nil if it's missing.
	named *groupservice.Group
	// otherGroups are the names of the groups besides named whose IDs are in the source of an edited policy.
	otherGroups []string
}

// checkPolicy returns an *EditedPolicyError if the policy was edited.
func (a administrators) checkPolicy() error {
	if !a.edited {
		return nil
	}

	return &EditedPolicyError{Groups: a.otherGroups}
}

// created returns what CreateAdministrator did on a database that held a, for the group that ensureAdministrators
// returned.
func (a administrators) created(group groupservice.Group) CreatedAdministrator {
	created := CreatedAdministrator{GroupName: group.Name.Value}
	if a.policy != nil && a.granted == nil {
		created.ReplacedSource = new(a.policy.Source.Value)
		created.ReplacedGroups = a.otherGroups
	}

	return created
}

// findAdministrators returns what the services find of the group and the policy administrators.
func findAdministrators(
	ctx context.Context, groups groupservice.GroupService, policies policyservice.PolicyService,
) (administrators, error) {
	allPolicies, err := policies.List(ctx, audit.SystemActor(), policyservice.ListFilter{}, 0, math.MaxInt)
	if err != nil {
		return administrators{}, err //nolint:wrapcheck // The service's error says what failed.
	}
	allGroups, err := groups.List(ctx, audit.SystemActor(), groupservice.ListFilter{}, 0, math.MaxInt)
	if err != nil {
		return administrators{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	return newAdministrators(allPolicies.Items, allGroups.Items), nil
}

// newAdministrators returns what policies and groups, which are all that a database holds, have of the group and the
// policy administrators.
func newAdministrators(policies []policyservice.Policy, groups []groupservice.Group) administrators {
	var found administrators
	named := slices.IndexFunc(groups, func(g groupservice.Group) bool { return g.Name.Value == administratorsGroupName })
	if named >= 0 {
		found.named = &groups[named]
	}
	policy := slices.IndexFunc(policies, func(p policyservice.Policy) bool {
		return p.Name.Value == administratorsPolicyName
	})
	if policy < 0 {
		return found
	}

	found.policy = &policies[policy]
	source := strings.TrimSpace(found.policy.Source.Value)
	found.edited = !isAdministratorsSource(source)
	for _, group := range groups {
		switch {
		case !strings.Contains(source, group.ID.String()):
		case !found.edited:
			found.granted = &group
		case group.Name.Value != administratorsGroupName:
			found.otherGroups = append(found.otherGroups, group.Name.Value)
		}
	}

	return found
}

// ensureAdministrators returns the group that the policy administrators grants everything, after creating or replacing
// what is missing for it according to found.
func ensureAdministrators(
	ctx context.Context, groups groupservice.GroupService, policies policyservice.PolicyService, found administrators,
) (groupservice.Group, error) {
	if found.granted != nil {
		return *found.granted, nil
	}

	var group groupservice.Group
	var err error
	if found.named != nil {
		group = *found.named
	} else {
		group, err = groups.Create(ctx, audit.SystemActor(), groupservice.GroupInput{Name: administratorsGroupName})
		if err != nil {
			return groupservice.Group{}, err //nolint:wrapcheck // The service's error says what failed.
		}
	}

	source := administratorsSource(group.ID)
	if found.policy == nil {
		_, err = policies.Create(ctx, audit.SystemActor(),
			policyservice.PolicyInput{Name: administratorsPolicyName, Source: source})
	} else {
		_, err = policies.Patch(ctx, audit.SystemActor(), found.policy.ID, policyservice.PolicyPatch{Source: &source})
	}
	if err != nil {
		return groupservice.Group{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	return group, nil
}

// newSystemGroupService returns the group service on db that allows everything.
func newSystemGroupService(db database.Querier) groupservice.GroupService {
	return groupservice.NewGroupService(grouprepo.NewPostgresGroupRepository(db), authz.AllowAll(), discardLogger())
}

// newSystemPolicyService returns the policy service on db that allows everything.
func newSystemPolicyService(db database.Querier) policyservice.PolicyService {
	return policyservice.NewPolicyService(policyrepo.NewPostgresPolicyRepository(db), authz.AllowAll(), schema(),
		discardLogger())
}
