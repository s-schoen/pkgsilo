import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  isSigningKeyExpired,
  isSigningKeyNotFound,
} from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

// Links the repository with this id to a signing key, or unlinks it with null, for the dialog that
// changes its signing key: it changes the key in repositoriesCollection, which shows the change at
// once, and patches only that field. A key that the API can't find for the actor (404) or that
// has expired (422) rejects with InlineEditError, which the dialog shows on its select; any other
// failure, a denied link (403) too, which the field's update or the key's use denies, shows a
// toast and rejects, as the collection's change rolls back. A denied change refreshes the
// permissions and the repositories by itself (invalidateOnForbidden).
export function useSaveRepositorySigningKey(id: string) {
  const collection = useDbClient().collection(repositoriesCollection);

  return useCallback(
    async (signingKeyId: string | null) => {
      const transaction = collection.update(id, (draft) => {
        draft.signingKeyId = signingKeyId;
      });
      try {
        await transaction.when("settled");
      } catch (error) {
        if (isSigningKeyNotFound(error)) {
          throw new InlineEditError(m.repositorySigningKeyNotFound(), { cause: error });
        }
        if (isSigningKeyExpired(error)) {
          throw new InlineEditError(m.repositorySigningKeyExpired(), { cause: error });
        }
        showToast({
          title:
            apiProblem(error).status === 403
              ? m.repositorySigningKeyForbidden()
              : m.repositorySaveFailed(),
          variant: "danger",
        });
        throw error;
      }
    },
    [collection, id],
  );
}
