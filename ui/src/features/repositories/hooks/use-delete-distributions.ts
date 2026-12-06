import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";

// The outcome of a delete: how many of the distributions the API deleted, of how many.
export type DeleteDistributionsResult = { deleted: number; count: number };

// Deletes distributions of the repository repositoryId, for its page's distributions tab and a
// distribution's page: it deletes each one from repositoryDistributionsCollection in a transaction
// of its own, which removes it at once and sends the delete to the API, and resolves once the API
// has answered for every one. A failed delete, a denied one (403) too, puts that distribution back
// alone; a denied one also
// refreshes the distributions and the repositories with their actions (invalidateOnForbidden),
// which hides the Delete that's no longer allowed. A toast reports the outcome: the deleted one by
// its name or the count of them, "Deleted n of m" when some failed, or the failure when none was
// deleted. It resolves with how many were deleted.
export function useDeleteDistributions(repositoryId: string) {
  const collection = useDbClient().collection(repositoryDistributionsCollection(repositoryId));

  return useCallback(
    async (distributions: Array<DistributionResponse>): Promise<DeleteDistributionsResult> => {
      const results = await Promise.allSettled(
        distributions.map(async (distribution) =>
          collection.delete(distributionKey(distribution)).when("settled"),
        ),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = distributions.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.repositoryDistributionDeleted({ name: distributionKey(distributions[0]) })
              : m.repositoryDistributionsDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({
          title: m.repositoryDistributionsDeletedPartly({ deleted, count }),
          variant: "danger",
        });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.repositoryDistributionsDeleteForbidden({ count })
            : m.repositoryDistributionsDeleteFailed({ count }),
          variant: "danger",
        });
      }
      return { deleted, count };
    },
    [collection],
  );
}
