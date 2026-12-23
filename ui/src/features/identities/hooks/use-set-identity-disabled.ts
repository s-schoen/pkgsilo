import { useDbClient } from "@tanstack/react-db";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { sessionsQueryKey } from "@/features/identities/api/sessions-collection.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

// The toasts of both changes.
const disableMessages = {
  done: m.identityDisableDone,
  failed: m.identityDisableFailed,
  forbidden: m.identityDisableForbidden,
};
const enableMessages = {
  done: m.identityEnableDone,
  failed: m.identityEnableFailed,
  forbidden: m.identityEnableForbidden,
};

// Disables or enables an identity, for its page: it changes identitiesCollection, which shows the
// change at once, and resolves to whether the API made it. A failed change, a denied one (403) too,
// rolls back. A toast reports the outcome. Disabling ends the identity's sessions, so they load again.
export function useSetIdentityDisabled() {
  const collection = useDbClient().collection(identitiesCollection);
  const queryClient = useQueryClient();

  return useCallback(
    async (identity: IdentityResponse, disabled: boolean): Promise<boolean> => {
      const messages = disabled ? disableMessages : enableMessages;
      try {
        await collection
          .update(identity.id, (draft) => {
            draft.disabled = disabled;
          })
          .when("settled");
      } catch (error) {
        showToast({
          title: apiProblem(error).status === 403 ? messages.forbidden() : messages.failed(),
          variant: "danger",
        });
        return false;
      }
      if (disabled) {
        void queryClient.invalidateQueries({ queryKey: sessionsQueryKey(identity.id) });
      }
      showToast({ title: messages.done({ name: identityName(identity) }), variant: "success" });
      return true;
    },
    [collection, queryClient],
  );
}
