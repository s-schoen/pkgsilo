import type { DataTableLoadFailure } from "@/components/ui/data-table";

// What loadFailureOf needs of the result of useLiveQuery.
type LiveQueryResult = {
  isLoadingError: boolean;
  health: { sources: ReadonlyArray<{ reloading: boolean }> } | undefined;
  // undefined for a query that's off, which can't fail.
  collection: { reload: () => Promise<void> } | undefined;
};

// The loadFailure of a DataTable that shows a live query, or undefined unless its collection failed
// to load: <DataTable rows={live.data} loadFailure={loadFailureOf(live)} … />. Its retry loads the
// collection again.
export function loadFailureOf(live: LiveQueryResult): DataTableLoadFailure | undefined {
  const { collection } = live;
  if (!live.isLoadingError || collection === undefined) {
    return undefined;
  }
  return {
    isRetrying: live.health?.sources.some((source) => source.reloading) ?? false,
    onRetry: () => {
      collection.reload().catch(() => {
        // The query is still in its error state, which the table shows.
      });
    },
  };
}
