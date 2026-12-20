package app

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"uuid"

	"github.com/jmoiron/sqlx"

	"pkgsilo/core/audit"
	"pkgsilo/core/authz"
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

// CreatedAdministrator says what CreateAdministrator did besides creating the identity.
type CreatedAdministrator struct {
	// GroupName is the name of the group that the identity became a member of.
	GroupName string
	// ReplacedSource is the source that the policy administrators had before it was replaced, which nothing else
	// keeps, or nil if it wasn't replaced.
	ReplacedSource *string
}

// CreateAdministrator is like CreateIdentity, and in the same transaction makes the identity a member of the group
// that the policy administrators grants everything.
//
// That is the group that the policy names, whatever the group is called, as long as the policy has its original source.
// If the policy is missing, was edited, or names a group that is gone, it's created or replaced for the group named
// administrators, which is created if it's missing.
//
// It returns an error wrapping groupservice.ErrGroupNameTaken or policyservice.ErrPolicyNameTaken, or the database's
// serialization failure, if another transaction changes the group or the policy at the same time. An error leaves
// nothing behind, so that the caller can try again.
func CreateAdministrator(
	ctx context.Context, db *sqlx.DB, in identityservice.IdentityInput, password string,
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

	groups := groupservice.NewGroupService(grouprepo.NewPostgresGroupRepository(tx), authz.AllowAll())
	group, replacedSource, err := ensureAdministrators(ctx, tx, groups)
	if err != nil {
		return CreatedAdministrator{}, err
	}
	if err := groups.AddMember(ctx, audit.SystemActor(), group.ID, identityID); err != nil {
		return CreatedAdministrator{}, err //nolint:wrapcheck // The service's error says what failed.
	}

	if err := tx.Commit(); err != nil {
		return CreatedAdministrator{}, fmt.Errorf("commit transaction: %w", err)
	}

	return CreatedAdministrator{GroupName: group.Name.Value, ReplacedSource: replacedSource}, nil
}

// ensureAdministrators returns the group that the policy administrators grants everything, after creating or replacing
// what is missing for it in tx, and the source of the policy if it replaced it.
func ensureAdministrators(
	ctx context.Context, tx *sqlx.Tx, groups groupservice.GroupService,
) (groupservice.Group, *string, error) {
	policies := policyservice.NewPolicyService(policyrepo.NewPostgresPolicyRepository(tx), authz.AllowAll(), schema())
	allPolicies, err := policies.List(ctx, audit.SystemActor(), 0, math.MaxInt)
	if err != nil {
		return groupservice.Group{}, nil, err //nolint:wrapcheck // The service's error says what failed.
	}
	allGroups, err := groups.List(ctx, audit.SystemActor(), groupservice.ListFilter{}, 0, math.MaxInt)
	if err != nil {
		return groupservice.Group{}, nil, err //nolint:wrapcheck // The service's error says what failed.
	}

	policyIndex := slices.IndexFunc(allPolicies.Items, func(p policyservice.Policy) bool {
		return p.Name.Value == administratorsPolicyName
	})
	if policyIndex >= 0 {
		source := strings.TrimSpace(allPolicies.Items[policyIndex].Source.Value)
		granted := slices.IndexFunc(allGroups.Items, func(g groupservice.Group) bool {
			return source == administratorsSource(g.ID)
		})
		if granted >= 0 {
			return allGroups.Items[granted], nil, nil
		}
	}

	var group groupservice.Group
	named := slices.IndexFunc(allGroups.Items, func(g groupservice.Group) bool {
		return g.Name.Value == administratorsGroupName
	})
	if named >= 0 {
		group = allGroups.Items[named]
	} else {
		group, err = groups.Create(ctx, audit.SystemActor(), groupservice.GroupInput{Name: administratorsGroupName})
		if err != nil {
			return groupservice.Group{}, nil, err //nolint:wrapcheck // The service's error says what failed.
		}
	}

	source := administratorsSource(group.ID)
	if policyIndex < 0 {
		_, err := policies.Create(ctx, audit.SystemActor(),
			policyservice.PolicyInput{Name: administratorsPolicyName, Source: source})
		if err != nil {
			return groupservice.Group{}, nil, err //nolint:wrapcheck // The service's error says what failed.
		}

		return group, nil, nil
	}

	replaced := allPolicies.Items[policyIndex]
	_, err = policies.Patch(ctx, audit.SystemActor(), replaced.ID, policyservice.PolicyPatch{Source: &source})
	if err != nil {
		return groupservice.Group{}, nil, err //nolint:wrapcheck // The service's error says what failed.
	}

	return group, &replaced.Source.Value, nil
}
