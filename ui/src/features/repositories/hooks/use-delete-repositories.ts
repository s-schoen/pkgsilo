import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// The outcome of a delete: how many of the repositories the API deleted, of how many.
export type DeleteRepositoriesResult = { deleted: number; count: number };

// Deletes repositories, with everything in them, for the list and a repository's page: it deletes
// each one from repositoriesCollection in a transaction of its own, which removes it at once and
// sends the delete to the API, and resolves once the API has answered for every one. A failed
// delete, a denied one (403) too, rolls that repository back alone. A toast reports the outcome:
// the deleted one by its name or the count of them, "Deleted n of m" when some failed, or the
// failure when none was deleted.
export function useDeleteRepositories() {
  const collection = useDbClient().collection(repositoriesCollection);

  return useCallback(
    async (repositories: Array<RepositoryResponse>): Promise<DeleteRepositoriesResult> => {
      const results = await Promise.allSettled(
        repositories.map(async ({ id }) => collection.delete(id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = repositories.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.repositoryDeleted({ name: repositoryName(repositories[0]) })
              : m.repositoriesDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({ title: m.repositoriesDeletedPartly({ deleted, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.repositoriesDeleteForbidden({ count })
            : m.repositoriesDeleteFailed({ count }),
          variant: "danger",
        });
      }
      return { deleted, count };
    },
    [collection],
  );
}
