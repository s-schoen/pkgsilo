import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import {
  getListAPIKeysQueryKey,
  useCreateAPIKey as useCreateAPIKeyMutation,
} from "@/api/gen/client/api-keys/api-keys.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem, invalidBodyMembers } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateKeyRequest } from "@/api/gen/client/model/createKeyRequest.ts";

// The members of a create request that the API can reject, for the form to show on their fields.
export type CreateAPIKeyField = "name" | "expiresAt";

// The outcome of a create: the created key, in full, which no other response shows; the members
// that the API rejected (422), for the form to show on their fields; or another failure, which a
// toast has shown already.
export type CreateAPIKeyResult =
  | { status: "created"; key: string }
  | { status: "invalid"; fields: Array<CreateAPIKeyField> }
  | { status: "failed" };

const fields: ReadonlyArray<CreateAPIKeyField> = ["name", "expiresAt"];

// Creates an API key of the identity identityId (POST /identities/{id}/api-keys), for the create
// dialog: create resolves once the API has answered, and isPending tells whether a create runs. Once
// created, the identity's list of keys (apiKeysCollection, whose query key is the list's) loads
// again, where it shows, so that it holds the new key. A denied one (403) shows a toast, and
// refreshes the permissions (invalidateOnForbidden); a 401 shows none, since it leads to the sign-in
// page (redirectOnUnauthorized); any other failure but a rejected member shows a toast too.
export function useCreateAPIKey(identityId: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useCreateAPIKeyMutation();

  const create = useCallback(
    async (request: CreateKeyRequest): Promise<CreateAPIKeyResult> => {
      let key: string | undefined;
      try {
        const response = await mutateAsync({ identityID: identityId, data: request });
        key = response.data.data.key;
      } catch (error) {
        const rejected = fields.filter((field) => invalidBodyMembers(error).includes(field));
        if (rejected.length > 0) {
          return { status: "invalid", fields: rejected };
        }
        const { status } = apiProblem(error);
        if (status !== 401) {
          showToast({
            title: status === 403 ? m.apiKeyCreateForbidden() : m.apiKeyCreateFailed(),
            variant: "danger",
          });
        }
        return { status: "failed" };
      }
      void queryClient.invalidateQueries({ queryKey: getListAPIKeysQueryKey(identityId) });
      if (key === undefined) {
        throw new Error("the API didn't answer a created API key with its key");
      }
      return { status: "created", key };
    },
    [identityId, mutateAsync, queryClient],
  );
  return { create, isPending };
}
