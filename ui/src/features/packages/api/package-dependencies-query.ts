import { getGetPackageDependenciesQueryOptions } from "@/api/gen/client/packages/packages.ts";

// The query of the dependencies that a package states (GET
// /repositories/{id}/packages/{packageId}/dependencies), for its page: the route's loader starts it,
// and PackageDependencies reads it with useQuery. A package never changes, so what it holds stays
// fresh.
export function packageDependenciesQueryOptions(repositoryId: string, packageId: string) {
  return getGetPackageDependenciesQueryOptions(repositoryId, packageId, {
    query: { staleTime: Infinity },
  });
}
