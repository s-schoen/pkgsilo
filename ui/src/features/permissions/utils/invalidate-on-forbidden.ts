import { onErrorResponse } from "@/api/fetch.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";

import type { QueryClient } from "@tanstack/react-query";

// The base of the API's paths, below which a collection and one of its objects alternate, whatever
// names the object: /api/v1/repositories/<id>/distributions/<name>. A single resource below an
// object, such as /api/v1/identities/<id>/password, takes a collection's place.
const apiBase = "/api/v1";

// The paths of the collections that the request to path is about: the one it addresses, without
// the object that it names, if any, and each one above it, since an object's allowedActions hold
// the actions on what's below it, such as a repository's repository:deleteDistribution. The
// outermost comes first: /api/v1/identities/<id> is about /api/v1/identities;
// /api/v1/repositories/<id>/distributions/<name> about /api/v1/repositories and
// /api/v1/repositories/<id>/distributions. A path outside the API is about itself.
export function collectionPaths(path: string): Array<string> {
  if (!path.startsWith(`${apiBase}/`)) {
    return [path];
  }
  const segments = path.slice(apiBase.length + 1).split("/");
  const paths: Array<string> = [];
  // A collection's segment is followed by its object's.
  for (let end = 1; end <= segments.length; end += 2) {
    paths.push([apiBase, ...segments.slice(0, end)].join("/"));
  }
  return paths;
}

// Whether a request of this method only reads.
function isRead(method: string): boolean {
  return ["GET", "HEAD"].includes(method.toUpperCase());
}

// Whether a query's key, whose first element is its path as the generated client builds it, is of
// the collection at path: the list or one of its objects.
function isOfCollection(queryKey: ReadonlyArray<unknown>, path: string): boolean {
  const [queryPath] = queryKey;
  if (typeof queryPath !== "string") {
    return false;
  }
  return (
    queryPath === path ||
    (queryPath.startsWith(`${path}/`) && !queryPath.slice(path.length + 1).includes("/"))
  );
}

// Refreshes what a denied write (403, fields-denied too) shows to be outdated, for every request of
// the generated client, whichever mutation or collection sent it: the signed-in identity's
// permissions, and the collections that the request was about (collectionPaths), whose objects'
// allowedActions may have changed too. A collection of TanStack DB loads through its query, so it
// refetches too.
// A denied read is left alone: it's a query of the collection that it would refresh, whose refetch
// would only be denied again, and so on without end. Returns the function that stops it.
export function invalidateOnForbidden(queryClient: QueryClient): () => void {
  return onErrorResponse(({ method, status, path }) => {
    if (status !== 403 || isRead(method)) {
      return;
    }
    // Every list, even one that no component shows at the moment: a route's requirePermission
    // reads it from the cache.
    void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix, refetchType: "all" });
    const collections = collectionPaths(path);
    void queryClient.invalidateQueries({
      predicate: (query) =>
        collections.some((collection) => isOfCollection(query.queryKey, collection)),
    });
  });
}
