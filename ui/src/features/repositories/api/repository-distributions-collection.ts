import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  deleteRepositoryDistribution,
  getListRepositoryDistributionsQueryKey,
  listRepositoryDistributions,
} from "@/api/gen/client/repositories/repositories.ts";
import { untagged } from "@/api/query-key.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { canReadRepositoryDistributions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { isDistributionNotFound } from "@/features/repositories/utils/api-problem.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// The most distributions that a page of the API's list holds.
const pageSize = 100;

// A distribution's key: its name, which is unique within its repository and which the API always
// sends, since every distribution of the list is readable to an actor that may read it.
export function distributionKey(distribution: DistributionResponse): string {
  return distribution.name ?? "";
}

function createRepositoryDistributionsCollection(repositoryId: string) {
  const id = `repository-distributions:${repositoryId}`;
  return collectionOptions(id, (client) => {
    const queryClient = client.requireDependency<QueryClient>("queryClient");

    return queryCollectionOptions({
      id,
      queryClient,
      queryKey: untagged(getListRepositoryDistributionsQueryKey(repositoryId)),
      // Every page, in the order the API created them, since the collection's queries see only
      // what it has loaded.
      queryFn: async ({ signal }) => {
        const distributions: Array<DistributionResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listRepositoryDistributions(
            repositoryId,
            { offset, limit: pageSize },
            { signal },
          );
          distributions.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return distributions;
      },
      getKey: distributionKey,
      // The repository page's loader waits for the first load, which the retries would hold up
      // for seconds; a refetch, as on the window's focus, loads the distributions again.
      retry: false,
      onDelete: async ({ transaction, collection }) => {
        const names = transaction.mutations.map(({ key }) => String(key));
        await Promise.all(
          names.map(async (name) => {
            try {
              await deleteRepositoryDistribution(repositoryId, name);
            } catch (error) {
              // Deleted already: either way, it leaves the list.
              if (!isDistributionNotFound(error)) {
                throw error;
              }
            }
          }),
        );
        await Promise.all(
          names.map(async (name) => {
            try {
              await collection.utils.writeDelete(name);
            } catch (error) {
              // A refetch removed it first.
              if (!(error instanceof DeleteOperationItemNotFoundError)) {
                throw error;
              }
            }
          }),
        );
      },
    });
  });
}

type RepositoryDistributionsCollection = ReturnType<typeof createRepositoryDistributionsCollection>;

// The descriptors by repository, so that each repository's stays the same object across renders.
const collections = new Map<string, RepositoryDistributionsCollection>();

// The distributions of the repository repositoryId, in the order they were created, one collection
// per repository, since the API lists them per repository (GET /repositories/{id}/distributions).
// The repository page's loader preloads it (preloadRepositoryDistributions); the distributions tab
// reads it with useLiveQuery and deletes from it through
// useDbClient().collection(repositoryDistributionsCollection(repositoryId)). A delete shows at once
// and is sent to the API; if it fails, the distribution comes back and the caller's transaction
// rejects with the API's error. Creating a distribution goes through the generated
// createRepositoryDistribution and then invalidates the query key (useCreateDistribution). Its query
// key is the list's, so that a denied write refreshes it, and the repositories with it, whose
// allowedActions hold the actions on the distributions (invalidateOnForbidden).
export function repositoryDistributionsCollection(
  repositoryId: string,
): RepositoryDistributionsCollection {
  let collection = collections.get(repositoryId);
  if (collection === undefined) {
    collection = createRepositoryDistributionsCollection(repositoryId);
    collections.set(repositoryId, collection);
  }
  return collection;
}

// Loads the repository page's distributions, for the route's loader, once repositoriesCollection
// has loaded, where the repository allows reading its distributions (useRepositoryPermissions). It
// doesn't fail the page: the tab says that the distributions failed to load, and loads them again.
export async function preloadRepositoryDistributions(dbClient: DbClient, repositoryId: string) {
  const repository = dbClient.collection(repositoriesCollection).get(repositoryId);
  if (repository === undefined || !canReadRepositoryDistributions(repository)) {
    return;
  }
  try {
    await loadCollection(dbClient.collection(repositoryDistributionsCollection(repositoryId)));
  } catch {
    // The tab shows the failure, with a button that loads the distributions again.
  }
}
