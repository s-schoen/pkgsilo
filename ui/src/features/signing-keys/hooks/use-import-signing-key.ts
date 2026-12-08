import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useImportSigningKey as useImportSigningKeyMutation } from "@/api/gen/client/signing-keys/signing-keys.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem, invalidBodyMembers } from "@/features/identities/utils/api-problem.ts";
import { invalidateSigningKeyLists } from "@/features/signing-keys/api/signing-keys-collection.ts";
import {
  invalidSigningKeyReason,
  isSigningKeyExists,
  isSigningKeyNameTaken,
} from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { ImportSigningKeyRequest } from "@/api/gen/client/model/importSigningKeyRequest.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// The fields of the Import dialog that a failure can concern: the key is the chosen file or the
// pasted text, whichever the dialog sent.
export type ImportSigningKeyField = "name" | "description" | "key";

// The outcome of an import: the imported key, with the API's id and perhaps nothing else, as an
// actor who may create but not read a key gets only its id; a failure for the dialog to show on
// the field it concerns or, without one, above the fields; or nothing to show, as for a 401, which
// leads to the sign-in page (redirectOnUnauthorized).
export type ImportSigningKeyResult =
  | { status: "created"; signingKey: SigningKeyResponse }
  | { status: "rejected"; field?: ImportSigningKeyField; message: string }
  | { status: "failed" };

// What the dialog says about a failed import.
function rejection(error: unknown): ImportSigningKeyResult {
  if (isSigningKeyNameTaken(error)) {
    return { status: "rejected", field: "name", message: m.signingKeyNameTaken() };
  }
  if (isSigningKeyExists(error)) {
    return { status: "rejected", field: "key", message: m.signingKeyImportExists() };
  }
  const reason = invalidSigningKeyReason(error);
  if (reason !== undefined) {
    return { status: "rejected", field: "key", message: m.signingKeyImportInvalid({ reason }) };
  }
  const members = invalidBodyMembers(error);
  if (members.includes("name")) {
    return { status: "rejected", field: "name", message: m.signingKeyNameInvalid() };
  }
  if (members.includes("description")) {
    return { status: "rejected", field: "description", message: m.signingKeyDescriptionInvalid() };
  }
  const { status } = apiProblem(error);
  if (status === 401) {
    return { status: "failed" };
  }
  return {
    status: "rejected",
    message: status === 403 ? m.signingKeyImportForbidden() : m.signingKeyImportFailed(),
  };
}

// Imports a signing key from its armored private key (POST /signing-keys/import), for the Import
// dialog: import resolves once the API has answered, and isPending tells whether an import runs.
// Once imported, a toast says so, and the lists of signing keys load again where they show
// (invalidateSigningKeyLists). A denied one (403) refreshes the permissions and the lists too
// (invalidateOnForbidden).
export function useImportSigningKey() {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useImportSigningKeyMutation();

  const importKey = useCallback(
    async (request: ImportSigningKeyRequest): Promise<ImportSigningKeyResult> => {
      let signingKey: SigningKeyResponse;
      try {
        const response = await mutateAsync({ data: request });
        signingKey = response.data.data;
      } catch (error) {
        return rejection(error);
      }
      void invalidateSigningKeyLists(queryClient);
      showToast({ title: m.signingKeyImported({ name: request.name }), variant: "success" });
      return { status: "created", signingKey };
    },
    [mutateAsync, queryClient],
  );
  return { importKey, isPending };
}
