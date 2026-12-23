package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/identity/service"
)

// Tools offers the identity tools.
type Tools struct {
	service service.IdentityService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the identity tools, which manage identities through svc.
func New(svc service.IdentityService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// identityTerm says what an identity is, for the tools that don't start from the actor's own.
	identityTerm = "An identity is a user of pkgsilo, a person or an agent, with a unique username and a " +
		"display name. It authenticates with API keys, and the policies of pkgsilo decide what it may do. "
	// masking says what the output holds.
	masking = "Fields that the policies do not allow you to read are absent from the output. createdBy and " +
		"updatedBy are the nil UUID for changes that pkgsilo made itself, such as creating the first identity. " +
		"allowedActions lists what the policies allow you to do to the identity, such as identity:delete or " +
		"identity:update:displayName, so that you can skip what would be denied. "
	// notFound says what identity_not_found means.
	notFound = "Fails with identity_not_found if no identity has the ID, or if the policies do not allow you " +
		"to read it: the two cases look the same. "
)

// Register adds the identity tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "identity_list",
		Description: "Lists the identities that the policies allow you to read, oldest first, one page at a " +
			"time. " + identityTerm +
			"With username, it lists only the identity with exactly that username, if the policies allow you to " +
			"read its username, so that you can find an identity by its username. " +
			mcpserver.PagingDescription +
			"Identities that you may not read are left out, as if they did not exist. " + masking,
		Kind: mcpserver.Read,
	}, t.list)
	reg.Add(mcpserver.Tool{
		Name:        "identity_get",
		Description: "Returns the identity with the given ID. " + identityTerm + masking + notFound,
		Kind:        mcpserver.Read,
	}, t.get)
	reg.Add(mcpserver.Tool{
		Name: "identity_create",
		Description: "Creates an identity, a new user of pkgsilo, and returns it. " + identityTerm +
			"The new identity has no API key and belongs to no group, so it can't authenticate and only the " +
			"policies for every identity apply to it. The output holds only its id if the policies do not " +
			"allow you to read it. " + masking +
			"Fails with username_taken if another identity has the username. " + mcpserver.WriteErrorsDescription,
		Kind:     mcpserver.Write,
		Additive: true,
	}, t.create)
	reg.Add(mcpserver.Tool{
		Name: "identity_update",
		Description: "Changes the username or the display name of an identity, or disables or enables it, and " +
			"returns the identity. " + identityTerm +
			"Set only the arguments to change: those that you leave out keep their values, even if they " +
			"change at the same time. With none set, it changes nothing. " +
			"Disabling an identity, such as that of someone who left, ends its sessions for good and keeps it from " +
			"authenticating in any way, also yourself if it is your own. Its password, API keys and groups stay, " +
			"and work again once it is enabled. " + masking + notFound +
			"Fails with username_taken if another identity has the new username. " +
			mcpserver.WriteErrorsDescription,
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.update)
	reg.Add(mcpserver.Tool{
		Name: "identity_whoami",
		Description: "Returns the identity that you act as: the user of pkgsilo whose API key authenticates you. " +
			"Every other tool acts as this identity, and the policies of pkgsilo decide what it may do. " +
			masking + "Fails with identity_not_found if the policies do not allow you to read your own identity.",
		Kind: mcpserver.Read,
	}, t.whoami)
}

func (t *Tools) list(
	ctx context.Context, actor uuid.UUID, in ListInput,
) (mcpserver.ListOutput[IdentityOutput], error) {
	page := in.Pagination()
	identities, err := t.service.List(ctx, actor, in.toFilter(), page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[IdentityOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(identities, page.Offset, toIdentityOutput), nil
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (IdentityOutput, error) {
	identity, err := t.service.Get(ctx, actor, in.ID)
	if err != nil {
		return IdentityOutput{}, translateError(err)
	}

	return toIdentityOutput(identity), nil
}

func (t *Tools) create(ctx context.Context, actor uuid.UUID, in CreateInput) (IdentityOutput, error) {
	identity, err := t.service.Create(ctx, actor, in.toInput())
	if err != nil {
		return IdentityOutput{}, translateError(err)
	}

	return toIdentityOutput(identity), nil
}

func (t *Tools) update(ctx context.Context, actor uuid.UUID, in UpdateInput) (IdentityOutput, error) {
	identity, err := t.service.Patch(ctx, actor, in.ID, in.toPatch())
	if err != nil {
		return IdentityOutput{}, translateError(err)
	}

	return toIdentityOutput(identity), nil
}

func (t *Tools) whoami(ctx context.Context, actor uuid.UUID, _ WhoamiInput) (IdentityOutput, error) {
	identity, err := t.service.Get(ctx, actor, actor)
	if err != nil {
		return IdentityOutput{}, translateError(err)
	}

	return toIdentityOutput(identity), nil
}
