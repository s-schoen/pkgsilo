import IconPackage from "@tabler/icons-react/icons/IconPackage";
import IconSendOff from "@tabler/icons-react/icons/IconSendOff";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";

import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { distributionPackagesQueryOptions } from "@/features/packages/api/distribution-packages-query.ts";
import { packageColumns } from "@/features/packages/components/package-columns.tsx";
import { usePublishAction } from "@/features/packages/hooks/use-publish-action.tsx";
import { useUnpublishPackages } from "@/features/packages/hooks/use-unpublish-packages.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableDeleteText } from "@/components/ui/data-table";

import styles from "@/features/packages/components/distribution-packages.module.css";

// The packages that none are, while the list loads or once it failed.
const noPackages: Array<PackageResponse> = [];

type DistributionPackagesProps = {
  // The repository that holds the distribution.
  repositoryId: string;
  // The distribution's name.
  distribution: string;
  // Whether the user may unpublish the package from some distribution
  // (usePackagePermissions().of(pkg).canUnpublish).
  canUnpublish: (pkg: PackageResponse) => boolean;
  // Whether the user may publish the package into some distribution (….canPublish).
  canPublish: (pkg: PackageResponse) => boolean;
  // Whether the user may read the repository's distributions, which "Promote to…" offers
  // (useRepositoryPermissions().of(repository).canReadDistributions).
  canReadDistributions: boolean;
};

// The Packages tab of a distribution's page: the packages published in it that the actor may
// read, in the API's order, with the Packages tab's columns and a search by name, from
// distributionPackagesQueryOptions, which the route's loader has loaded. Each row links to its
// package's page. The user unpublishes packages from the distribution, one or the selected ones,
// after a confirmation, where canUnpublish allows it, and promotes the selected ones into another
// distribution, where canPublish allows it (usePublishAction); without a package that may be
// unpublished or published, the rows aren't selectable. The API decides it per distribution, so a denied one answers 403, which a
// toast reports.
export function DistributionPackages({
  repositoryId,
  distribution,
  canUnpublish,
  canPublish,
  canReadDistributions,
}: DistributionPackagesProps) {
  const {
    data: packages = noPackages,
    isPending,
    isLoadingError,
    isFetching,
    refetch,
  } = useQuery(distributionPackagesQueryOptions(repositoryId, distribution));
  const unpublish = useUnpublishPackages(repositoryId, distribution);
  const { bulkActions, dialog: promoteDialog } = usePublishAction({
    repositoryId,
    packages,
    canPublish,
    canReadDistributions,
    source: distribution,
  });
  const canUnpublishSome = packages.some(canUnpublish);
  // The words of the list's delete, which unpublishes from this distribution: the packages stay in
  // the pool and in their other distributions.
  const unpublishText = useMemo<DataTableDeleteText>(
    () => ({
      label: m.packageUnpublish,
      title: (count) => m.distributionPackagesUnpublishTitle({ count, distribution }),
      description: m.distributionPackagesUnpublishDescription,
      icon: IconSendOff,
    }),
    [distribution],
  );

  return (
    <div className={styles.list}>
      <DataTable
        label={m.packages()}
        columns={packageColumns}
        rows={packages}
        isLoading={isPending}
        loadFailure={
          isLoadingError ? { isRetrying: isFetching, onRetry: () => void refetch() } : undefined
        }
        getRowId={(pkg) => pkg.id}
        getRowHref={(pkg) =>
          routeHref("/repositories/$id/packages/$packageId", {
            id: repositoryId,
            packageId: pkg.id,
          })
        }
        hasDisplayOptions={false}
        bulkActions={bulkActions}
        onDelete={
          canUnpublishSome
            ? async (selected) => {
                await unpublish(selected);
              }
            : undefined
        }
        canDelete={canUnpublish}
        deleteText={unpublishText}
        emptyState={
          <DataTableEmptyState icon={IconPackage} message={m.distributionPackagesEmpty()} />
        }
      />
      {promoteDialog}
    </div>
  );
}
