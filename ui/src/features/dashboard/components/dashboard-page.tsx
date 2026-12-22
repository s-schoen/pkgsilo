import { useLiveQuery } from "@tanstack/react-db";
import { useNavigate } from "@tanstack/react-router";

import { useGetPackageOverview } from "@/api/gen/client/package-overview/package-overview.ts";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { DashboardEmptyState } from "@/features/dashboard/components/dashboard-empty-state.tsx";
import { DashboardTiles } from "@/features/dashboard/components/dashboard-tiles.tsx";
import { LatestUploads } from "@/features/dashboard/components/latest-uploads.tsx";
import { NeedsAttention } from "@/features/dashboard/components/needs-attention.tsx";
import { RepositoryChart } from "@/features/dashboard/components/repository-chart.tsx";
import { UploadsChart } from "@/features/dashboard/components/uploads-chart.tsx";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/dashboard/components/dashboard-page.module.css";

// The start page, at /: what needs attention, and how much there is of what the signed-in identity
// may read. The route's loader has loaded the repositories, the signing keys, the identities and the
// package overview, which load again when the page opens and when the window gets the focus. What the
// identity may not read is left out; an identity that may read no repositories, and so no packages
// either, sees a welcome instead. An overview that fails to load leaves out what it shows until a
// refetch loads it, and what needs attention says that signing keys which failed to load are missing.
export function DashboardPage() {
  const { data: repositories } = useLiveQuery((q) =>
    q.from({ repository: repositoriesCollection }),
  );
  const { data: signingKeys, isReady: hasSigningKeys } = useLiveQuery((q) =>
    q.from({ key: signingKeysCollection }),
  );
  const { data: response, dataUpdatedAt, errorUpdatedAt } = useGetPackageOverview();
  const { canList, canCreate } = useRepositoryPermissions();
  const { canRead: canReadPackages } = usePackagePermissions();
  const navigate = useNavigate();
  const overview = response?.data.data;
  // When the overview last answered, or failed to: the page's data is as of then.
  const now = new Date(Math.max(dataUpdatedAt, errorUpdatedAt));

  return (
    <>
      <PageHeader title={m.dashboard()} />
      {canList && repositories.length > 0 ? (
        <div className={styles.sections}>
          <NeedsAttention
            repositories={repositories}
            signingKeys={hasSigningKeys ? signingKeys : undefined}
            overview={canReadPackages ? overview?.repositories : undefined}
            now={now}
          />
          <DashboardTiles
            repositories={repositories}
            overview={canReadPackages ? overview?.repositories : undefined}
          />
          {canReadPackages && overview && (
            <div className={styles.charts}>
              {overview.repositories && (
                <RepositoryChart
                  overview={overview.repositories}
                  repositories={repositories}
                  onOpen={(id) => {
                    void navigate({ to: "/repositories/$id", params: { id } });
                  }}
                />
              )}
              {overview.uploads && <UploadsChart uploads={overview.uploads} now={now} />}
            </div>
          )}
          {canReadPackages && (
            <LatestUploads packages={overview?.latest ?? []} repositories={repositories} />
          )}
        </div>
      ) : (
        <DashboardEmptyState
          canList={canList}
          canCreate={canCreate}
          onCreate={() => {
            void navigate({ to: "/repositories/new" });
          }}
        />
      )}
    </>
  );
}
