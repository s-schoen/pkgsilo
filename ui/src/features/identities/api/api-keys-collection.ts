import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  deleteAPIKey,
  getListAPIKeysQueryKey,
  listAPIKeys,
} from "@/api/gen/client/api-keys/api-keys.ts";
import { untagged } from "@/api/query-key.ts";
import { apiKeyReadAction } from "@/features/identities/hooks/use-api-key-permissions.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// The most API keys that a page of the API's list holds.
const pageSize = 100;

function createAPIKeysCollection(identityId: string) {
  const id = `api-keys:${identityId}`;
  return collectionOptions(id, (client) =>
    queryCollectionOptions({
      id,
      queryClient: client.requireDependency<QueryClient>("queryClient"),
      queryKey: untagged(getListAPIKeysQueryKey(identityId)),
      // Every page, since the collection's queries see only what it has loaded.
      queryFn: async ({ signal }) => {
        const keys: Array<KeyResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listAPIKeys(identityId, { offset, limit: pageSize }, { signal });
          keys.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return keys;
      },
      getKey: (key) => key.id,
      // The identity page's loader waits for the first load, which the retries would hold up for
      // seconds; a refetch, as on the window's focus, loads the keys again.
      retry: false,
      onDelete: async ({ transaction, collection }) => {
        const removeFromList = async (keyId: string) => {
          try {
            await collection.utils.writeDelete(keyId);
          } catch (error) {
            // A refetch removed it first.
            if (!(error instanceof DeleteOperationItemNotFoundError)) {
              throw error;
            }
          }
        };
        await Promise.all(
          transaction.mutations.map(async ({ key }) => {
            const keyId = String(key);
            try {
              await deleteAPIKey(identityId, keyId);
            } catch (error) {
              // Deleted already, or hidden from the actor since, as its identity is: either way,
              // it leaves the list. A hidden one still works, so the caller gets the error and
              // doesn't report the key as deleted.
              if (apiProblem(error).status === 404) {
                await removeFromList(keyId);
              }
              throw error;
            }
            await removeFromList(keyId);
          }),
        );
      },
    }),
  );
}

type APIKeysCollection = ReturnType<typeof createAPIKeysCollection>;

// The descriptors by identity, so that each identity's stays the same object across renders.
const collections = new Map<string, APIKeysCollection>();

// The API keys of the identity identityId that the actor may read, one collection per identity,
// since the API lists them per identity (GET /identities/{id}/api-keys). The identity page's loader
// preloads it (preloadAPIKeys); the API keys tab reads it with useLiveQuery and deletes from it
// through useDbClient().collection(apiKeysCollection(identityId)). A delete shows at once and is
// sent to the API; if it fails, the key comes back and the caller's transaction rejects with the
// API's error. After a 404 the transaction rejects too, but the key stays out of the list. Its query
// key is the list's, so that a denied write refreshes it (invalidateOnForbidden).
export function apiKeysCollection(identityId: string): APIKeysCollection {
  let collection = collections.get(identityId);
  if (collection === undefined) {
    collection = createAPIKeysCollection(identityId);
    collections.set(identityId, collection);
  }
  return collection;
}

// Loads the identity page's API keys, for the route's loader, where the permissions list without
// owner, which the authenticated route has loaded, allows reading API keys (useAPIKeyPermissions).
// It doesn't fail the page: the tab says that the keys failed to load, and loads them again.
export async function preloadAPIKeys(
  queryClient: QueryClient,
  dbClient: DbClient,
  identityId: string,
) {
  const response = await queryClient.ensureQueryData(permissionsQueryOptions());
  if (!allowsAction(allowedActionsOf(response), apiKeyReadAction)) {
    return;
  }
  try {
    await loadCollection(dbClient.collection(apiKeysCollection(identityId)));
  } catch {
    // The tab shows the failure, with a button that loads the keys again.
  }
}
