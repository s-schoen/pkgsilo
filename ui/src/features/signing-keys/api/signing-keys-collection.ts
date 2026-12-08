import { queryCollectionOptions } from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  getListSigningKeysQueryKey,
  listSigningKeys,
} from "@/api/gen/client/signing-keys/signing-keys.ts";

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
// the API leaves them out. The list page's loader preloads it; the page reads it with
// useLiveQuery. Its query key is the list's, so that invalidateSigningKeyLists and a denied write
// (invalidateOnForbidden) load it again.
export const signingKeysCollection = collectionOptions("signing-keys", (client) =>
  queryCollectionOptions<SigningKeyRow>({
    id: "signing-keys",
    queryClient: client.requireDependency<QueryClient>("queryClient"),
    queryKey: getListSigningKeysQueryKey(),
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
  }),
);
