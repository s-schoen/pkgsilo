import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { publishPackage, unpublishPackage } from "@/api/gen/client/packages/packages.ts";
import { getListRepositoryDistributionsQueryKey } from "@/api/gen/client/repositories/repositories.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { invalidatePackageLists } from "@/features/packages/api/repository-packages-collection.ts";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import {
  isPackageNotPublished,
  versionTooOldMessage,
} from "@/features/packages/utils/package-problem.ts";
import { isDistributionNotFound } from "@/features/repositories/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

// Publishes the package pkg of the repository repositoryId into a distribution of it (PUT
// /repositories/{id}/packages/{packageId}/distributions/{name}), for the package's page, and
// resolves once the API has answered. A toast reports the outcome: published, denied for that
// distribution (403, which also refreshes the permissions and the package's allowedActions through
// invalidateOnForbidden), a distribution that's gone, whose list then loads again, a version
// that the distribution wouldn't keep (version-too-old), or another failure. Whatever the API answered, the repository's package lists load again, which show the
// package's distributions.
export function usePublishPackage(repositoryId: string, pkg: PackageResponse) {
  const queryClient = useQueryClient();

  return useCallback(
    async (distribution: string) => {
      const name = packageLabel(pkg);
      try {
        await publishPackage(repositoryId, pkg.id, distribution);
        showToast({ title: m.packagePublished({ name, distribution }), variant: "success" });
      } catch (error) {
        const { status } = apiProblem(error);
        if (status === 401) {
          // The sign-in page follows (redirectOnUnauthorized).
          return;
        }
        if (isDistributionNotFound(error)) {
          void queryClient.invalidateQueries({
            queryKey: getListRepositoryDistributionsQueryKey(repositoryId),
          });
        }
        showToast({
          title:
            status === 403
              ? m.packagePublishForbidden({ name, distribution })
              : isDistributionNotFound(error)
                ? m.packagePublishDistributionMissing({ distribution })
                : (versionTooOldMessage(error) ?? m.packagePublishFailed({ name, distribution })),
          variant: "danger",
        });
      }
      await invalidatePackageLists(queryClient, repositoryId);
    },
    [repositoryId, pkg, queryClient],
  );
}

// Unpublishes the package pkg of the repository repositoryId from distributions (DELETE
// /repositories/{id}/packages/{packageId}/distributions/{name}), for the package's page: one
// request per distribution, and resolves once the API has answered for every one. A distribution
// that the package has left already counts as unpublished. A toast reports the outcome: the
// distribution it left or the count of them, "Unpublished from n of m" when some failed, or the
// failure when it left none, saying so when the API denied every one (403, which also refreshes the
// permissions and the package's allowedActions through invalidateOnForbidden). Then the
// repository's package lists load again, which show the package's distributions.
export function useUnpublishPackage(repositoryId: string, pkg: PackageResponse) {
  const queryClient = useQueryClient();

  return useCallback(
    async (distributions: ReadonlyArray<string>) => {
      const results = await Promise.allSettled(
        distributions.map(async (distribution) => {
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
      const name = packageLabel(pkg);
      const count = distributions.length;
      const unpublished = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.packageUnpublished({ name, distribution: distributions[0] })
              : m.packageUnpublishedMany({ name, count }),
          variant: "success",
        });
      } else if (unpublished > 0) {
        showToast({
          title: m.packageUnpublishedPartly({ name, unpublished, count }),
          variant: "danger",
        });
      } else if (!failures.every((error) => apiProblem(error).status === 401)) {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.packageUnpublishForbidden({ name, count })
            : m.packageUnpublishFailed({ name, count }),
          variant: "danger",
        });
      }
      await invalidatePackageLists(queryClient, repositoryId);
    },
    [repositoryId, pkg, queryClient],
  );
}
