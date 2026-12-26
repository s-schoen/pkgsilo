import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useUpdatePublications } from "@/api/gen/client/packages/packages.ts";
import { getListRepositoryDistributionsQueryKey } from "@/api/gen/client/repositories/repositories.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { invalidatePackageLists } from "@/features/packages/api/repository-packages-collection.ts";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import {
  isPackageNotFound,
  versionTooOldMessage,
} from "@/features/packages/utils/package-problem.ts";
import { isDistributionNotFound } from "@/features/repositories/utils/api-problem.ts";
import { isSigningKeyExpired } from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

// The outcome of publishing packages: done, which a toast has said, whether they're published or
// one of them is gone, so that the same packages can't be published again; a failure for the dialog
// to show, which may be that the distribution is gone; or nothing to show, as for a 401, which leads
// to the sign-in page (redirectOnUnauthorized).
export type PublishPackagesResult =
  | { status: "done" }
  | { status: "rejected"; message: string; isDistributionMissing: boolean }
  | { status: "failed" };

// What the dialog says about a failed publish of count packages.
function rejectionMessage(error: unknown, count: number, distribution: string): string {
  if (isDistributionNotFound(error)) {
    return m.packagePublishDistributionMissing({ distribution });
  }
  if (isSigningKeyExpired(error)) {
    return m.packagesPublishKeyExpired();
  }
  if (apiProblem(error).status === 403) {
    return m.packagesPublishForbidden({ count, distribution });
  }
  return versionTooOldMessage(error) ?? m.packagesPublishFailed({ distribution });
}

// Publishes packages of the repository repositoryId into one of its distributions in one step (POST
// /repositories/{id}/packages/publications), for the publish dialog: either all of them are
// published or none, and one that the distribution holds already stays. publish resolves once the
// API has answered, and isPending tells whether a publish runs. Whatever the API answered, the
// repository's package lists load again where they show; a missing distribution loads its
// distributions again too, and a denied publish (403) refreshes the permissions and the lists with
// their actions (invalidateOnForbidden).
export function usePublishPackages(repositoryId: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useUpdatePublications();

  const publish = useCallback(
    async (
      packages: ReadonlyArray<PackageResponse>,
      distribution: string,
    ): Promise<PublishPackagesResult> => {
      const count = packages.length;
      let result: PublishPackagesResult = { status: "done" };
      try {
        await mutateAsync({
          repositoryID: repositoryId,
          data: { distribution, publish: packages.map(({ id }) => id) },
        });
        showToast({
          title:
            count === 1
              ? m.packagePublished({ name: packageLabel(packages[0]), distribution })
              : m.packagesPublished({ count, distribution }),
          variant: "success",
        });
      } catch (error) {
        if (apiProblem(error).status === 401) {
          return { status: "failed" };
        }
        if (isPackageNotFound(error)) {
          showToast({ title: m.packagesPublishPackageMissing(), variant: "danger" });
        } else {
          const isDistributionMissing = isDistributionNotFound(error);
          if (isDistributionMissing) {
            void queryClient.invalidateQueries({
              queryKey: getListRepositoryDistributionsQueryKey(repositoryId),
            });
          }
          result = {
            status: "rejected",
            message: rejectionMessage(error, count, distribution),
            isDistributionMissing,
          };
        }
      }
      void invalidatePackageLists(queryClient, repositoryId);
      return result;
    },
    [repositoryId, mutateAsync, queryClient],
  );
  return { publish, isPending };
}
