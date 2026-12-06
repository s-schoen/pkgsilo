import {
  getGetRepositoryDistributionQueryKey,
  getGetRepositoryDistributionQueryOptions,
} from "@/api/gen/client/repositories/repositories.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";

import type { QueryClient } from "@tanstack/react-query";

// The query of one distribution of the repository repositoryId (GET
// /repositories/{id}/distributions/{name}), for its page: the route's loader prefetches it
// (prefetchRepositoryDistribution), and the page reads it with useQuery. It doesn't retry, since the
// loader waits for it and a 404 says at once that the page doesn't exist.
export function repositoryDistributionQueryOptions(repositoryId: string, name: string) {
  return getGetRepositoryDistributionQueryOptions(repositoryId, name, { query: { retry: false } });
}

// Loads a distribution's page's distribution, for the route's loader. It doesn't fail the page:
// the page renders the failure, such as the 404 of a distribution that isn't there.
export async function prefetchRepositoryDistribution(
  queryClient: QueryClient,
  repositoryId: string,
  name: string,
) {
  await queryClient.prefetchQuery(repositoryDistributionQueryOptions(repositoryId, name));
}

// Forgets the distribution once it's deleted, so that a later visit of its page doesn't show it
// from the cache before the API's 404 arrives.
export function removeRepositoryDistribution(
  queryClient: QueryClient,
  repositoryId: string,
  name: string,
) {
  queryClient.removeQueries({ queryKey: getGetRepositoryDistributionQueryKey(repositoryId, name) });
}

// Whether the distribution's read failed since it isn't there: the API answers 404 for a
// repository or a distribution that doesn't exist, or that the actor can't read, alike.
export function isMissingDistribution(error: unknown): boolean {
  return apiProblem(error).status === 404;
}
