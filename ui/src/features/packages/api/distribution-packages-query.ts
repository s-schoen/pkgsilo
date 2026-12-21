import { queryOptions } from "@tanstack/react-query";

import { getListPackagesQueryKey, listPackages } from "@/api/gen/client/packages/packages.ts";
import { untagged } from "@/api/query-key.ts";
import { packageReadAction } from "@/features/packages/hooks/use-package-permissions.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// The most packages that a page of the API's list holds.
const pageSize = 100;

// The packages of the repository repositoryId that are published in its distribution distribution
// and that the actor may read, in the API's order (by name, then the newest version first, then by
// architecture): every page of GET /repositories/{id}/packages?distribution=<name>, for the
// distribution's page. Its key is a filtered list's, below the repository's packages, so that a
// write that changes them (invalidatePackageLists) and a denied one (invalidateOnForbidden) load it
// again. It doesn't retry, since the route's loader waits for it.
export function distributionPackagesQueryOptions(repositoryId: string, distribution: string) {
  return queryOptions({
    queryKey: untagged(getListPackagesQueryKey(repositoryId, { distribution })),
    queryFn: async ({ signal }) => {
      const packages: Array<PackageResponse> = [];
      let offset: number | null = 0;
      while (offset !== null) {
        const page = await listPackages(
          repositoryId,
          { distribution, offset, limit: pageSize },
          { signal },
        );
        packages.push(...page.data.data);
        offset = page.data.pagination.nextOffset;
      }
      return packages;
    },
    retry: false,
  });
}

// Loads a distribution's page's packages, for the route's loader, where the permissions list
// without owner allows reading packages (packageReadAction). It doesn't fail the page: packages
// that fail to load leave the list empty until a refetch loads them.
export async function prefetchDistributionPackages(
  queryClient: QueryClient,
  repositoryId: string,
  distribution: string,
) {
  const response = await queryClient.ensureQueryData(permissionsQueryOptions());
  if (!allowsAction(allowedActionsOf(response), packageReadAction)) {
    return;
  }
  await queryClient.prefetchQuery(distributionPackagesQueryOptions(repositoryId, distribution));
}
