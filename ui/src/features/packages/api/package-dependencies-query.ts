import { getGetPackageDependenciesQueryOptions } from "@/api/gen/client/packages/packages.ts";
import { repositoryPackagesCollection } from "@/features/packages/api/repository-packages-collection.ts";
import { canReadPackageDependencies } from "@/features/packages/hooks/use-package-permissions.ts";

import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// The query of the dependencies that a package states (GET
// /repositories/{id}/packages/{packageId}/dependencies), for its page: the route's loader starts it
// (prefetchPackageDependencies), and PackageDependencies reads it with useQuery. A package never
// changes, so what it holds stays fresh.
export function packageDependenciesQueryOptions(repositoryId: string, packageId: string) {
  return getGetPackageDependenciesQueryOptions(repositoryId, packageId, {
    query: { staleTime: Infinity },
  });
}

// Starts to load the dependencies of a package's page, for the route's loader, once the
// repository's packages have loaded, where the package allows reading its dependencies
// (usePackagePermissions). The page doesn't wait for them, since the API reads them from the
// package's file: their section shows that they load, or that they failed to.
export function prefetchPackageDependencies(
  queryClient: QueryClient,
  dbClient: DbClient,
  repositoryId: string,
  packageId: string,
) {
  const pkg = dbClient.collection(repositoryPackagesCollection(repositoryId)).get(packageId);
  if (pkg === undefined || !canReadPackageDependencies(pkg)) {
    return;
  }
  // prefetchQuery never rejects.
  void queryClient.prefetchQuery(packageDependenciesQueryOptions(repositoryId, packageId));
}
