import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  deleteSigningKey,
  getListSigningKeysQueryKey,
  listSigningKeys,
  patchSigningKey,
} from "@/api/gen/client/signing-keys/signing-keys.ts";
import { untagged } from "@/api/query-key.ts";
import { isSigningKeyNotFound } from "@/features/signing-keys/utils/signing-key-problem.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// The most signing keys that a page of the API's list holds.
const pageSize = 100;

// A signing key of the list, with its position in the API's order (by creation time), which the
// collection doesn't keep: it holds its rows by key. A live query orders by position to list them
// as the API does.
export type SigningKeyRow = SigningKeyResponse & { position: number };

// Marks every list of signing keys stale, the whole list and each filtered one, and refetches
// those that are shown: for a write that changes which keys they hold or what the keys say, such
// as a generated or an imported key.
export async function invalidateSigningKeyLists(queryClient: QueryClient) {
  await queryClient.invalidateQueries({ queryKey: getListSigningKeysQueryKey() });
}

// Every signing key that the actor may read, with the fields it may read: the others are absent, as
// the API leaves them out. The list's and a key's page's loaders preload it; the pages read it with
// useLiveQuery and change it through useDbClient().collection(signingKeysCollection): a change of
// the name, the description or the expiry, and a delete, show at once and are sent to the API. Once
// the API answers, its answer replaces the change, a changed expiry's refreshed public key too; if
// it fails, the change rolls back and the caller's transaction rejects with the API's error. Its
// query key is the list's, so that invalidateSigningKeyLists and a denied write
// (invalidateOnForbidden) load it again.
export const signingKeysCollection = collectionOptions("signing-keys", (client) =>
  queryCollectionOptions<SigningKeyRow>({
    id: "signing-keys",
    queryClient: client.requireDependency<QueryClient>("queryClient"),
    queryKey: untagged(getListSigningKeysQueryKey()),
    // Every page, in the API's order, since the collection's queries see only what it has loaded.
    queryFn: async ({ signal }) => {
      const keys: Array<SigningKeyResponse> = [];
      let offset: number | null = 0;
      while (offset !== null) {
        const page = await listSigningKeys({ offset, limit: pageSize }, { signal });
        keys.push(...page.data.data);
        offset = page.data.pagination.nextOffset;
      }
      return keys.map((key, position) => ({ ...key, position }));
    },
    getKey: (key) => key.id,
    // Patches only the fields that changed, so that a field the actor may not write, or another
    // user changed meanwhile, stays as it is. A null expiry is a change too: to never.
    onUpdate: async ({ transaction, collection }) => {
      const updated = await Promise.all(
        transaction.mutations.map(async ({ key, changes, original }) => {
          const response = await patchSigningKey(String(key), {
            name: changes.name,
            description: changes.description,
            expiresAt: changes.expiresAt,
          });
          // The API's answer has no position: the key keeps its place in the list.
          return { ...response.data.data, position: original.position };
        }),
      );
      await collection.utils.writeUpsert(updated);
    },
    onDelete: async ({ transaction, collection }) => {
      const keys = transaction.mutations.map(({ key }) => String(key));
      await Promise.all(
        keys.map(async (id) => {
          try {
            await deleteSigningKey(id);
          } catch (error) {
            // Deleted already, or hidden from the actor since: either way, it leaves the list.
            if (!isSigningKeyNotFound(error)) {
              throw error;
            }
          }
        }),
      );
      await Promise.all(
        keys.map(async (id) => {
          try {
            await collection.utils.writeDelete(id);
          } catch (error) {
            // A refetch removed it first.
            if (!(error instanceof DeleteOperationItemNotFoundError)) {
              throw error;
            }
          }
        }),
      );
    },
  }),
);
