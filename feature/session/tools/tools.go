package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/session/service"
)

// Tools offers the session tools.
type Tools struct {
	service service.SessionService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the session tools, which read and end sessions through svc.
func New(svc service.SessionService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// sessionTerm says what a session is, and that the tools never show its token.
	sessionTerm = "A session keeps a browser logged in as an identity, a user of pkgsilo, after a login with the " +
		"identity's password. It ends when the user logs out, when it is idle for too long or reaches its " +
		"maximum age, or when it is deleted. An identity can have several sessions, one per login. You " +
		"authenticate with an API key, so none of them is your own connection. No tool returns a session's token. "
	// identityNotFound says what identity_not_found means.
	identityNotFound = "Fails with identity_not_found if the identity does not exist, or if the policies do not " +
		"allow you to read it: the two cases look the same. "
)

// Register adds the session tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "session_list",
		Description: "Lists the sessions of an identity that the policies allow you to read, oldest login first, " +
			"one page at a time. " + sessionTerm +
			"Use it to review where an identity is logged in, or to find the session to end with session_delete. " +
			"clientIp and userAgent are the IP address and the user agent of the login; later ones are not " +
			"tracked. " + mcpserver.PagingDescription +
			"Expired sessions are left out, and so are sessions that you may not read, though those still work. " +
			"Fields that the policies do not allow you to read are absent from the output. " +
			"allowedActions lists what the policies allow you to do to the session, such as session:delete, so " +
			"that you can skip what would be denied. " + identityNotFound,
		Kind: mcpserver.Read,
	}, t.list)
	reg.Add(mcpserver.Tool{
		Name: "session_delete",
		Description: "Ends a session of an identity at once: its browser is logged out, while the identity's " +
			"other sessions and its API keys keep working. It can't be undone, but the identity can log in " +
			"again with its password; to keep it out, disable it with identity_update, which ends all its " +
			"sessions. " + sessionTerm +
			"Find the session with session_list, whose IP address and user agent are those of the login, not of " +
			"the last use. The output is empty. " + identityNotFound +
			"Fails with session_not_found if the identity has no session with the ID, such as one of another " +
			"identity, if the session has expired, or if the policies do not allow you to read it: the cases " +
			"look the same. " +
			"Fails with forbidden if the policies allow you to read the session, but not to delete it; nothing " +
			"is changed then.",
		Kind: mcpserver.Delete,
	}, t.delete)
}

func (t *Tools) list(
	ctx context.Context, actor uuid.UUID, in ListInput,
) (mcpserver.ListOutput[SessionOutput], error) {
	page := in.Pagination()
	sessions, err := t.service.List(ctx, actor, in.IdentityID, page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[SessionOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(sessions, page.Offset, toSessionOutput), nil
}

func (t *Tools) delete(ctx context.Context, actor uuid.UUID, in DeleteInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Delete(ctx, actor, in.IdentityID, in.ID); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}
