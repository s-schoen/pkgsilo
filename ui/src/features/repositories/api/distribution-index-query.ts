import { getGetDistributionIndexQueryOptions } from "@/api/gen/client/indexes/indexes.ts";

import type { QueryClient } from "@tanstack/react-query";

// The query of a distribution's current index (GET /repositories/{id}/distributions/{name}/index),
// for its page's Index and Use tabs: the route's loader prefetches it
// (prefetchDistributionIndex), and the tabs read it with useQuery. It doesn't retry, since a 404
// says at once that there's no index yet.
export function distributionIndexQueryOptions(repositoryId: string, name: string) {
  return getGetDistributionIndexQueryOptions(repositoryId, name, { query: { retry: false } });
}

// Loads a distribution's index, for the route's loader. It doesn't fail the page: the Index tab
// renders the failure.
export async function prefetchDistributionIndex(
  queryClient: QueryClient,
  repositoryId: string,
  name: string,
) {
  await queryClient.prefetchQuery(distributionIndexQueryOptions(repositoryId, name));
}
