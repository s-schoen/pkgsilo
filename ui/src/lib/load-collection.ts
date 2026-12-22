import type { QueryClient, QueryKey } from "@tanstack/react-query";

// What loadCollection needs of a collection of TanStack DB.
type LoadableCollection = {
  status: string;
  preload: () => Promise<void>;
  reload: () => Promise<void>;
};

// Loads a collection for a route's loader, unless it has loaded already, and rejects if that fails.
// Use it instead of the collection's own preload(), which never recovers from a failed first load:
// it rejects with the same error each time without a request, so that the page would stay broken
// until the user reloads the app. This one sends the request again.
export async function loadCollection(collection: LoadableCollection): Promise<void> {
  await (collection.status === "error" ? collection.reload() : collection.preload());
}

// Loads a collection that a page can do without, for the page's loader: it never rejects, and it
// waits for the first request only. If that fails, the retries go on without the page, whose live
// query isn't ready (isReady) until one succeeds. The query key is the collection's.
export async function loadOptionalCollection(
  queryClient: QueryClient,
  queryKey: QueryKey,
  collection: LoadableCollection,
) {
  const cache = queryClient.getQueryCache();
  function isRetrying() {
    const state = cache.find({ queryKey, exact: true })?.state;
    return state?.fetchStatus === "fetching" && state.fetchFailureCount > 0;
  }

  await new Promise<void>((resolve) => {
    function done() {
      unsubscribe();
      resolve();
    }
    const unsubscribe = cache.subscribe(() => {
      if (isRetrying()) {
        done();
      }
    });
    loadCollection(collection).then(done, done);
    // Another page may have started the load, whose first request has failed already.
    if (isRetrying()) {
      done();
    }
  });
}
