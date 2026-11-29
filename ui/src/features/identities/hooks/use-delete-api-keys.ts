import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiKeysCollection } from "@/features/identities/api/api-keys-collection.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";

// Deletes API keys of the identity identityId, for its page's API keys tab: it deletes each one
// from apiKeysCollection in a transaction of its own, which removes it at once and sends the delete
// to the API, and resolves once the API has answered for every one. A failed delete, a denied one
// (403) too, rolls that key back alone. A toast reports the outcome, as useDeleteIdentities' does:
// the deleted key by its name or the count of them, "Deleted n of m" when some failed, or the
// failure when none was deleted.
export function useDeleteAPIKeys(identityId: string) {
  const collection = useDbClient().collection(apiKeysCollection(identityId));

  return useCallback(
    async (keys: Array<KeyResponse>) => {
      const results = await Promise.allSettled(
        keys.map(async ({ id }) => collection.delete(id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = keys.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        const name = keys[0].name;
        showToast({
          title:
            count === 1 && name !== undefined
              ? m.apiKeyDeleted({ name })
              : m.apiKeysDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({ title: m.apiKeysDeletedPartly({ deleted, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.apiKeysDeleteForbidden({ count })
            : m.apiKeysDeleteFailed({ count }),
          variant: "danger",
        });
      }
    },
    [collection],
  );
}
