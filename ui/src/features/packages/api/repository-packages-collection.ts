import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  deletePackage,
  getListPackagesQueryKey,
  listPackages,
} from "@/api/gen/client/packages/packages.ts";
import { untagged } from "@/api/query-key.ts";
import { packageReadAction } from "@/features/packages/hooks/use-package-permissions.ts";
import { isPackageNotFound } from "@/features/packages/utils/package-problem.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// The most packages that a page of the API's list holds.
const pageSize = 100;

// A package of a list, with its position in the API's order, which the collection doesn't keep:
// it holds its rows by key. A live query orders by position to list them as the API does, since the
// version order needs each format's version comparison.
export type PackageRow = PackageResponse & { position: number };

// Marks every list of the repository's packages stale, the whole list and each filtered one, such
// as a distribution's (getListPackagesQueryKey(repositoryId, params)), and refetches those that are
// shown: for a write that changes which packages they hold or what the packages say.
export async function invalidatePackageLists(queryClient: QueryClient, repositoryId: string) {
  await queryClient.invalidateQueries({ queryKey: getListPackagesQueryKey(repositoryId) });
}

function createRepositoryPackagesCollection(repositoryId: string) {
  const id = `repository-packages:${repositoryId}`;
  return collectionOptions(id, (client) => {
    const queryClient = client.requireDependency<QueryClient>("queryClient");

    return queryCollectionOptions<PackageRow>({
      id,
      queryClient,
      queryKey: untagged(getListPackagesQueryKey(repositoryId)),
      // Every page, in the API's order (by name, then the newest version first, then by
      // architecture), since the collection's queries see only what it has loaded.
      queryFn: async ({ signal }) => {
        const packages: Array<PackageResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listPackages(repositoryId, { offset, limit: pageSize }, { signal });
          packages.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return packages.map((pkg, position) => ({ ...pkg, position }));
      },
      getKey: (pkg) => pkg.id,
      // The repository page's loader waits for the first load, which the retries would hold up
      // for seconds; a refetch, as on the window's focus, loads the packages again.
      retry: false,
      onDelete: async ({ transaction, collection }) => {
        const ids = transaction.mutations.map(({ key }) => String(key));
        await Promise.all(
          ids.map(async (packageId) => {
            try {
              await deletePackage(repositoryId, packageId);
            } catch (error) {
              // Deleted already: either way, it leaves the list.
              if (!isPackageNotFound(error)) {
                throw error;
              }
            }
          }),
        );
        await Promise.all(
          ids.map(async (packageId) => {
            try {
              await collection.utils.writeDelete(packageId);
            } catch (error) {
              // A refetch removed it first.
              if (!(error instanceof DeleteOperationItemNotFoundError)) {
                throw error;
              }
            }
          }),
        );
        await invalidatePackageLists(queryClient, repositoryId);
      },
    });
  });
}

type RepositoryPackagesCollection = ReturnType<typeof createRepositoryPackagesCollection>;

// The descriptors by repository, so that each repository's stays the same object across renders.
const collections = new Map<string, RepositoryPackagesCollection>();

// The packages of the repository repositoryId that the actor may read, with their positions in the
// API's order (PackageRow), one
// collection per repository, since the API lists them per repository (GET
// /repositories/{id}/packages). The repository page's loader preloads it
// (preloadRepositoryPackages); the Packages tab reads it with useLiveQuery and deletes from it
// through useDbClient().collection(repositoryPackagesCollection(repositoryId)). A delete shows at
// once and is sent to the API; if it fails, the package comes back and the caller's transaction
// rejects with the API's error; once it succeeds, the repository's other package lists refetch
// (invalidatePackageLists). Its query key is the list's, so that a denied write refreshes it
// (invalidateOnForbidden).
export function repositoryPackagesCollection(repositoryId: string): RepositoryPackagesCollection {
  let collection = collections.get(repositoryId);
  if (collection === undefined) {
    collection = createRepositoryPackagesCollection(repositoryId);
    collections.set(repositoryId, collection);
  }
  return collection;
}

// Loads the repository page's packages, for the route's loader, where the permissions list without
// owner allows reading packages (packageReadAction). It doesn't fail the page: the tab says that
// the packages failed to load, and loads them again.
export async function preloadRepositoryPackages(
  queryClient: QueryClient,
  dbClient: DbClient,
  repositoryId: string,
) {
  const response = await queryClient.ensureQueryData(permissionsQueryOptions());
  if (!allowsAction(allowedActionsOf(response), packageReadAction)) {
    return;
  }
  try {
    await loadCollection(dbClient.collection(repositoryPackagesCollection(repositoryId)));
  } catch {
    // The tab shows the failure, with a button that loads the packages again.
  }
}
