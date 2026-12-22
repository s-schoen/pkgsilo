import type { DataTableLoadFailure } from "@/components/ui/data-table";

// What loadFailureOf needs of the result of useLiveQuery.
type LiveQueryResult = {
  isLoadingError: boolean;
  health: { sources: ReadonlyArray<{ reloading: boolean }> } | undefined;
  collection: { reload: () => Promise<void> };
};

// The loadFailure of a DataTable that shows a live query, or undefined unless its collection failed
// to load: <DataTable rows={live.data} loadFailure={loadFailureOf(live)} … />. Its retry loads the
// collection again.
export function loadFailureOf(live: LiveQueryResult): DataTableLoadFailure | undefined {
  if (!live.isLoadingError) {
    return undefined;
  }
  return {
    isRetrying: live.health?.sources.some((source) => source.reloading) ?? false,
    onRetry: () => {
      live.collection.reload().catch(() => {
        // The query is still in its error state, which the table shows.
      });
    },
  };
}
