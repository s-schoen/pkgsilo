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
