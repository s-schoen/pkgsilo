import type { QueryKey } from "@tanstack/react-query";

// The generated query keys carry the data of their generated hook (DataTag), which the query
// client and the collections infer the cached data from. A collection, or a query of its own,
// caches other data under the key, its rows, so it takes the key without the tag.
export function untagged(key: QueryKey): QueryKey {
  return [...key];
}
