import { createFileRoute } from "@tanstack/react-router";

import { getListIdentitiesQueryKey } from "@/api/gen/client/identities/identities.ts";
import { getGetPackageOverviewQueryOptions } from "@/api/gen/client/package-overview/package-overview.ts";
import { getListSigningKeysQueryKey } from "@/api/gen/client/signing-keys/signing-keys.ts";
import { DashboardErrorPage } from "@/features/dashboard/components/dashboard-error-page.tsx";
import { DashboardPage } from "@/features/dashboard/components/dashboard-page.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { loadCollection, loadOptionalCollection } from "@/lib/load-collection.ts";

// The dashboard, with the package overview, the repositories, the signing keys that sign them and
// the identities that resolve who uploaded a package. Only the repositories fail the page, which
// has nothing to show without them. The others don't fail it, nor hold it up with retries: the page
// shows what it has, and loads the overview again.
export const Route = createFileRoute("/_authenticated/")({
  loader: async ({ context: { queryClient, dbClient } }) => {
    await Promise.all([
      queryClient
        .ensureQueryData({ ...getGetPackageOverviewQueryOptions(), retry: false })
        .catch(() => undefined),
      loadCollection(dbClient.collection(repositoriesCollection)),
      loadOptionalCollection(
        queryClient,
        getListSigningKeysQueryKey(),
        dbClient.collection(signingKeysCollection),
      ),
      loadOptionalCollection(
        queryClient,
        getListIdentitiesQueryKey(),
        dbClient.collection(identitiesCollection),
      ),
    ]);
  },
  // The page waits for the loader each time it opens, instead of showing at once what the last visit
  // left: a live query on a collection that failed doesn't notice that the loader loads it again.
  // Without a failure, everything is cached and the loader takes no time.
  gcTime: 0,
  component: DashboardPage,
  errorComponent: DashboardErrorPage,
});
