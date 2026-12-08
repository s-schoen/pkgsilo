package api

import (
	"net/http"

	"pkgsilo/core/envelope"
	"pkgsilo/core/openapi"
	"pkgsilo/core/request"
)

// Docs describes the signing key endpoints of Routes in the OpenAPI document.
func Docs() openapi.Section {
	id := openapi.PathID("id", "The ID of the signing key.")
	// writeProblems are the problems of a request that changes a signing key.
	writeProblems := []envelope.ProblemType{
		envelope.ForbiddenProblem, request.FieldsDeniedType, signingKeyNotFoundType, signingKeyNameTakenType,
		signingKeyExpiryUnchangeableType,
	}

	return openapi.Section{
		Name: "Signing keys",
		Description: "A signing key is an OpenPGP key that signs repositories, so that apt and dnf can verify " +
			"what they download. pkgsilo generates it, or it's imported, and keeps its private key encrypted at " +
			"rest: no response but an export holds the private key. Its name, description and expiry can be " +
			"changed; everything else comes from the key. Changing the expiry re-issues the key's self-signatures " +
			"under the same fingerprint, so clients need the refreshed public key. Fields that the policies don't " +
			"allow the caller to read are absent from a response.",
		Operations: []openapi.Operation{
			{
				Method: http.MethodGet, Pattern: "/", ID: "listSigningKeys", Summary: "List signing keys",
				Description: "Lists the signing keys that the caller may read, oldest first. The others are left " +
					"out, as if they didn't exist. With name, it lists only the key with exactly that name, if the " +
					"caller may read its name.",
				Parameters: []openapi.Parameter{
					openapi.QueryString(nameParam, "The exact name of the signing key to list."),
				},
				Responses: []openapi.Response{openapi.Collection[SigningKeyResponse]("A page of signing keys.")},
			},
			{
				Method: http.MethodPost, Pattern: "/", ID: "generateSigningKey", Summary: "Generate a signing key",
				Description: "Generates a v4 RSA-4096 key that signs with SHA-512, a primary key without subkeys, " +
					"under one user ID. Generating takes a few seconds.",
				Body:      openapi.JSONBody[GenerateSigningKeyRequest]("The new signing key."),
				Responses: []openapi.Response{openapi.Created[SigningKeyResponse]("The new signing key.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, request.FieldsDeniedType, signingKeyNameTakenType, signingKeyExistsType,
				},
			},
			{
				Method: http.MethodPost, Pattern: "/import", ID: "importSigningKey", Summary: "Import a signing key",
				Description: "Imports an existing OpenPGP private key, decrypting it with its passphrase, if any, " +
					"which isn't kept. The key is stored as it is, with all its user IDs and subkeys, and its " +
					"origin is imported. A key that can't sign repositories is answered with invalid-signing-key, " +
					"whose detail says why; one whose fingerprint another key has, even one hidden from the " +
					"caller, with signing-key-exists. There's no MCP tool for it, so that the private key never " +
					"passes through a model's context.",
				Body:      openapi.JSONBody[ImportSigningKeyRequest]("The signing key to import."),
				Responses: []openapi.Response{openapi.Created[SigningKeyResponse]("The imported signing key.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, request.FieldsDeniedType, signingKeyNameTakenType, signingKeyExistsType,
					invalidSigningKeyType,
				},
			},
			{
				Method: http.MethodGet, Pattern: "/{id}", ID: "getSigningKey", Summary: "Get a signing key",
				Description: "Returns a signing key, with its public key. One that the caller may not read is " +
					"answered like a missing one.",
				Parameters: []openapi.Parameter{id},
				Responses:  []openapi.Response{openapi.Resource[SigningKeyResponse]("The signing key.")},
				Problems:   []envelope.ProblemType{signingKeyNotFoundType},
			},
			{
				Method: http.MethodPut, Pattern: "/{id}", ID: "replaceSigningKey", Summary: "Replace a signing key",
				Description: "Sets every settable field of a signing key: its name, description and expiry. A new " +
					"expiry re-issues the key's self-signatures under the same fingerprint, so clients need the " +
					"refreshed public key; it's answered with invalid-body if it isn't in the future, and with " +
					"signing-key-expiry-unchangeable if the key holds no secret key material for its primary key.",
				Parameters: []openapi.Parameter{id},
				Body:       openapi.JSONBody[ReplaceSigningKeyRequest]("The fields of the signing key."),
				Responses:  []openapi.Response{openapi.Resource[SigningKeyResponse]("The changed signing key.")},
				Problems:   writeProblems,
			},
			{
				Method: http.MethodPatch, Pattern: "/{id}", ID: "patchSigningKey", Summary: "Change a signing key",
				Description: "Changes the fields of a signing key that the JSON Merge Patch sets, and keeps the " +
					"others. A new expiry is changed as by replacing the key.",
				Parameters: []openapi.Parameter{id},
				Body:       openapi.MergePatchBody[PatchSigningKeyRequest]("The fields to change."),
				Responses:  []openapi.Response{openapi.Resource[SigningKeyResponse]("The changed signing key.")},
				Problems:   writeProblems,
			},
			{
				Method: http.MethodDelete, Pattern: "/{id}", ID: "deleteSigningKey", Summary: "Delete a signing key",
				Description: "Deletes a signing key with its private key. This can't be undone: what it signed " +
					"can't be signed by it again. A key that a repository links can't be deleted: the problem " +
					"signing-key-in-use names no repository, since some may be hidden from the caller.",
				Parameters: []openapi.Parameter{id},
				Responses:  []openapi.Response{openapi.NoContent("The signing key is deleted.")},
				Problems: []envelope.ProblemType{
					envelope.ForbiddenProblem, signingKeyNotFoundType, signingKeyInUseType,
				},
			},
			{
				Method: http.MethodPost, Pattern: "/{id}/export", ID: "exportSigningKey",
				Summary: "Export a signing key",
				Description: "Returns the private key of a signing key, unprotected by any passphrase, so that it " +
					"can be used or backed up elsewhere. It needs signingkey:export, which reading the key doesn't " +
					"grant, and it takes no body. Every export is logged at warn level, the only record of it, and " +
					"the response must not be cached. There's no MCP tool for it, so that the private key never " +
					"passes through a model's context.",
				Parameters: []openapi.Parameter{id},
				Responses: []openapi.Response{
					openapi.Resource[ExportedSigningKeyResponse]("The private key of the signing key."),
				},
				Problems: []envelope.ProblemType{
					envelope.BadRequestProblem, envelope.ForbiddenProblem, signingKeyNotFoundType,
				},
			},
		},
	}
}
