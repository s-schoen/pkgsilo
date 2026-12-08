import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useGenerateSigningKey as useGenerateSigningKeyMutation } from "@/api/gen/client/signing-keys/signing-keys.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem, invalidBodyMembers } from "@/features/identities/utils/api-problem.ts";
import { invalidateSigningKeyLists } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { isSigningKeyNameTaken } from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { GenerateSigningKeyRequest } from "@/api/gen/client/model/generateSigningKeyRequest.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// The fields of the Generate dialog that a failure can concern.
export type GenerateSigningKeyField =
  | "name"
  | "description"
  | "userName"
  | "userEmail"
  | "expiresAt";

// The outcome of a generation: the generated key, with the API's id and perhaps nothing else, as an
// actor who may create but not read a key gets only its id; the failures for the dialog to show on
// the fields they concern, or, without one, above the fields; or nothing to show, as for a 401,
// which leads to the sign-in page (redirectOnUnauthorized).
export type GenerateSigningKeyResult =
  | { status: "created"; signingKey: SigningKeyResponse }
  | { status: "rejected"; fields: Partial<Record<GenerateSigningKeyField, string>> }
  | { status: "rejected"; message: string }
  | { status: "failed" };

// What the dialog says about a member that the API rejected (422 invalid-body), by member.
const invalidMessages: Record<GenerateSigningKeyField, () => string> = {
  name: m.signingKeyNameInvalid,
  description: m.signingKeyDescriptionInvalid,
  userName: m.signingKeyUserNameInvalid,
  userEmail: m.signingKeyUserEmailInvalid,
  expiresAt: m.signingKeyExpiresOnPast,
};

function isGenerateField(member: string): member is GenerateSigningKeyField {
  return Object.hasOwn(invalidMessages, member);
}

// What the dialog says about a failed generation.
function rejection(error: unknown): GenerateSigningKeyResult {
  if (isSigningKeyNameTaken(error)) {
    return { status: "rejected", fields: { name: m.signingKeyNameTaken() } };
  }
  const members = invalidBodyMembers(error).filter(isGenerateField);
  if (members.length > 0) {
    return {
      status: "rejected",
      fields: Object.fromEntries(members.map((member) => [member, invalidMessages[member]()])),
    };
  }
  const { status } = apiProblem(error);
  if (status === 401) {
    return { status: "failed" };
  }
  return {
    status: "rejected",
    message: status === 403 ? m.signingKeyGenerateForbidden() : m.signingKeyGenerateFailed(),
  };
}

// Generates a signing key (POST /signing-keys), for the Generate dialog: generate resolves once the
// API has answered, which takes a few seconds, since it makes an RSA-4096 key, and isPending tells
// whether a generation runs. Once generated, a toast says so, and the lists of signing keys load
// again where they show (invalidateSigningKeyLists). A denied one (403) refreshes the permissions
// and the lists too (invalidateOnForbidden).
export function useGenerateSigningKey() {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useGenerateSigningKeyMutation();

  const generate = useCallback(
    async (request: GenerateSigningKeyRequest): Promise<GenerateSigningKeyResult> => {
      let signingKey: SigningKeyResponse;
      try {
        const response = await mutateAsync({ data: request });
        signingKey = response.data.data;
      } catch (error) {
        return rejection(error);
      }
      void invalidateSigningKeyLists(queryClient);
      showToast({ title: m.signingKeyGenerated({ name: request.name }), variant: "success" });
      return { status: "created", signingKey };
    },
    [mutateAsync, queryClient],
  );
  return { generate, isPending };
}
