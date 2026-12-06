import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { repositoryPackagesCollection } from "@/features/packages/api/repository-packages-collection.ts";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

// The outcome of a delete: how many of the packages the API deleted, of how many.
export type DeletePackagesResult = { deleted: number; count: number };

// Deletes packages of the repository repositoryId, for its page's Packages tab and a package's page: it deletes each one
// from repositoryPackagesCollection in a transaction of its own, which removes it at once and sends
// the delete to the API, and resolves once the API has answered for every one. A failed delete, a
// denied one (403) too, puts that package back alone; a denied one also refreshes the packages with
// their actions (invalidateOnForbidden), which hides the Delete that's no longer allowed. A toast
// reports the outcome: the deleted one by its name and version or the count of them, "Deleted n of
// m" when some failed, or the failure when none was deleted.
export function useDeletePackages(repositoryId: string) {
  const collection = useDbClient().collection(repositoryPackagesCollection(repositoryId));

  return useCallback(
    async (packages: Array<PackageResponse>): Promise<DeletePackagesResult> => {
      const results = await Promise.allSettled(
        packages.map(async (pkg) => collection.delete(pkg.id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = packages.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.packageDeleted({ name: packageLabel(packages[0]) })
              : m.packagesDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({ title: m.packagesDeletedPartly({ deleted, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.packagesDeleteForbidden({ count })
            : m.packagesDeleteFailed({ count }),
          variant: "danger",
        });
      }
      return { deleted, count };
    },
    [collection],
  );
}
