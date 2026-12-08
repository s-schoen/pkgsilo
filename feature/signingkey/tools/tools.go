package tools

import (
	"context"
	"uuid"

	"pkgsilo/core/mcpserver"
	"pkgsilo/feature/signingkey/service"
)

// Tools offers the signing key tools.
type Tools struct {
	service service.SigningKeyService
}

var _ mcpserver.Toolset = (*Tools)(nil)

// New returns the signing key tools, which manage signing keys through svc.
func New(svc service.SigningKeyService) *Tools {
	return &Tools{service: svc}
}

// Parts of the tools' descriptions that several tools share.
const (
	// signingKeyTerm says what a signing key is, and what no tool does.
	signingKeyTerm = "A signing key is an OpenPGP key that signs repositories, so that apt and dnf can verify " +
		"what they download; clients import its public key. Its name, description and expiry can be changed, " +
		"everything else comes from the key. No tool imports or exports a key, since its private key would pass through " +
		"your context: use the REST API's POST /api/v1/signing-keys/import and " +
		"POST /api/v1/signing-keys/{id}/export for that. "
	// masking says what the output holds.
	masking = "Fields that the policies do not allow you to read are absent from the output. allowedActions " +
		"lists what the policies allow you to do to the key, such as signingkey:update:name or signingkey:delete, " +
		"so that you can skip what would be denied. "
	// notFound says what signing_key_not_found means.
	notFound = "Fails with signing_key_not_found if the key does not exist, or if the policies do not allow you " +
		"to read it: the two cases look the same. "
	// nameTaken says what signing_key_name_taken means.
	nameTaken = "Fails with signing_key_name_taken if another key has the name, even one that you may not read. "
)

// Register adds the signing key tools to reg.
func (t *Tools) Register(reg *mcpserver.Registry) {
	reg.Add(mcpserver.Tool{
		Name: "signingkey_list",
		Description: "Lists the signing keys that the policies allow you to read, oldest first, one page at a " +
			"time. " + signingKeyTerm + "With name, it lists only the key with exactly that name, if the policies " +
			"allow you to read its name, so that you can find a key by its name. " + mcpserver.PagingDescription +
			"Keys that you may not read are left out, as if they did not exist. " + masking,
		Kind: mcpserver.Read,
	}, t.list)
	reg.Add(mcpserver.Tool{
		Name:        "signingkey_get",
		Description: "Returns the signing key with the given ID, with its public key. " + signingKeyTerm + masking + notFound,
		Kind:        mcpserver.Read,
	}, t.get)
	reg.Add(mcpserver.Tool{
		Name: "signingkey_generate",
		Description: "Generates a new RSA-4096 signing key under one user ID and returns it. This takes a few " +
			"seconds. " + signingKeyTerm + "The output holds only its id if the policies do not allow you to read " +
			"it. " + masking + nameTaken + "Fails with invalid_user_id or invalid_expiry if the key can't hold " +
			"userName, userEmail or expiresAt. " + mcpserver.WriteErrorsDescription,
		Kind:     mcpserver.Write,
		Additive: true,
	}, t.generate)
	reg.Add(mcpserver.Tool{
		Name: "signingkey_update",
		Description: "Changes the name, the description or the expiry of a signing key and returns it. " +
			signingKeyTerm + "Leave them all out to change nothing. A new expiry re-issues the key's " +
			"self-signatures under the same fingerprint, so clients need its refreshed public key afterwards. " +
			masking + notFound + nameTaken + "Fails with invalid_expiry if expiresAt isn't in the future, and with " +
			"expiry_unchangeable if the key holds no secret key material for its primary key; nothing is changed " +
			"then. " + mcpserver.WriteErrorsDescription,
		Kind:       mcpserver.Write,
		Idempotent: true,
	}, t.update)
	reg.Add(mcpserver.Tool{
		Name: "signingkey_delete",
		Description: "Deletes a signing key with its private key, so that nothing can sign with it any more. This " +
			"can't be undone. " + signingKeyTerm + "The output is empty. " + notFound + "Fails with forbidden if " +
			"the policies allow you to read the key, but not to delete it, and with signing_key_in_use while a " +
			"repository is signed with it; nothing is deleted then.",
		Kind: mcpserver.Delete,
	}, t.delete)
}

func (t *Tools) list(
	ctx context.Context, actor uuid.UUID, in ListInput,
) (mcpserver.ListOutput[SigningKeyOutput], error) {
	page := in.Pagination()
	keys, err := t.service.List(ctx, actor, in.toFilter(), page.Offset, page.Limit)
	if err != nil {
		return mcpserver.ListOutput[SigningKeyOutput]{}, translateError(err)
	}

	return mcpserver.NewListOutput(keys, page.Offset, toSigningKeyOutput), nil
}

func (t *Tools) get(ctx context.Context, actor uuid.UUID, in GetInput) (SigningKeyOutput, error) {
	key, err := t.service.Get(ctx, actor, in.ID)
	if err != nil {
		return SigningKeyOutput{}, translateError(err)
	}

	return toSigningKeyOutput(key), nil
}

func (t *Tools) generate(ctx context.Context, actor uuid.UUID, in GenerateInput) (SigningKeyOutput, error) {
	key, err := t.service.Generate(ctx, actor, in.toInput())
	if err != nil {
		return SigningKeyOutput{}, translateError(err)
	}

	return toSigningKeyOutput(key), nil
}

func (t *Tools) update(ctx context.Context, actor uuid.UUID, in UpdateInput) (SigningKeyOutput, error) {
	key, err := t.service.Patch(ctx, actor, in.ID, in.toPatch())
	if err != nil {
		return SigningKeyOutput{}, translateError(err)
	}

	return toSigningKeyOutput(key), nil
}

func (t *Tools) delete(ctx context.Context, actor uuid.UUID, in GetInput) (mcpserver.DoneOutput, error) {
	if err := t.service.Delete(ctx, actor, in.ID); err != nil {
		return mcpserver.DoneOutput{}, translateError(err)
	}

	return mcpserver.DoneOutput{}, nil
}
