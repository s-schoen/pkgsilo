import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { unpublishPackage } from "@/api/gen/client/packages/packages.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { invalidatePackageLists } from "@/features/packages/api/repository-packages-collection.ts";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import { isPackageNotPublished } from "@/features/packages/utils/package-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

// Unpublishes packages of the repository repositoryId from its distribution distribution (DELETE
// /repositories/{id}/packages/{packageId}/distributions/{name}), for the distribution's page: one
// request per package, and resolves once the API has answered for every one. A package that has
// left the distribution already counts as unpublished. A toast reports the outcome: the package
// that left by its name and version or the count of them, "Unpublished n of m" when some failed,
// or the failure when none left, saying so when the API denied every one (403, which also
// refreshes the permissions and the packages' allowedActions through invalidateOnForbidden). Then
// the repository's package lists load again, the distribution's with them.
export function useUnpublishPackages(repositoryId: string, distribution: string) {
  const queryClient = useQueryClient();

  return useCallback(
    async (packages: ReadonlyArray<PackageResponse>) => {
      const results = await Promise.allSettled(
        packages.map(async (pkg) => {
          try {
            await unpublishPackage(repositoryId, pkg.id, distribution);
          } catch (error) {
            // Unpublished already: either way, it's not there.
            if (!isPackageNotPublished(error)) {
              throw error;
            }
          }
        }),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = packages.length;
      const unpublished = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.packageUnpublished({ name: packageLabel(packages[0]), distribution })
              : m.distributionPackagesUnpublished({ count, distribution }),
          variant: "success",
        });
      } else if (unpublished > 0) {
        showToast({
          title: m.distributionPackagesUnpublishedPartly({ unpublished, count, distribution }),
          variant: "danger",
        });
      } else if (!failures.every((error) => apiProblem(error).status === 401)) {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.distributionPackagesUnpublishForbidden({ count, distribution })
            : m.distributionPackagesUnpublishFailed({ count, distribution }),
          variant: "danger",
        });
      }
      await invalidatePackageLists(queryClient, repositoryId);
    },
    [repositoryId, distribution, queryClient],
  );
}
