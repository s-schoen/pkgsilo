import { createFileRoute } from "@tanstack/react-router";

import { getGetPackageOverviewQueryOptions } from "@/api/gen/client/package-overview/package-overview.ts";
import { DashboardPage } from "@/features/dashboard/components/dashboard-page.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";

// The dashboard, with the package overview, the repositories, the signing keys that sign them and
// the identities that resolve who uploaded a package. An overview that fails to load doesn't fail
// the page, nor hold it up with retries: the page loads it again.
export const Route = createFileRoute("/_authenticated/")({
  loader: async ({ context }) => {
    await Promise.all([
      context.queryClient
        .ensureQueryData({ ...getGetPackageOverviewQueryOptions(), retry: false })
        .catch(() => undefined),
      context.dbClient.collection(repositoriesCollection).preload(),
      context.dbClient.collection(signingKeysCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: DashboardPage,
});
