import IconPackage from "@tabler/icons-react/icons/IconPackage";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import IconUpload from "@tabler/icons-react/icons/IconUpload";
import { useLiveQuery } from "@tanstack/react-db";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { repositoryPackagesCollection } from "@/features/packages/api/repository-packages-collection.ts";
import {
  packageColumns,
  packageColumnsWithPublication,
} from "@/features/packages/components/package-columns.tsx";
import { UploadPackageDialog } from "@/features/packages/components/upload-package-dialog.tsx";
import { useDeletePackages } from "@/features/packages/hooks/use-delete-packages.ts";
import { usePublishAction } from "@/features/packages/hooks/use-publish-action.tsx";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { DataTableDeleteText, DataTableSearchProps } from "@/components/ui/data-table";

import styles from "@/features/packages/components/packages-tab.module.css";

// The words of the list's delete, whose confirmation says that the packages leave every
// distribution with their files.
const deleteText: DataTableDeleteText = {
  label: m.packageDelete,
  title: (count) => m.packagesDeleteTitle({ count }),
  description: m.packagesDeleteDescription,
  icon: IconTrash,
};

type PackagesTabProps = {
  // The repository whose packages the tab shows.
  repositoryId: string;
  // The repository's format, which the upload's file picker offers; undefined where the actor can't
  // read it.
  format: RepositoryResponseFormat | undefined;
  // Whether the user may upload a package (usePackagePermissions().canCreate).
  canUpload: boolean;
  // Whether the user may read the repository's distributions, which the upload and "Publish to…"
  // offer.
  canReadDistributions: boolean;
  // Whether the user may delete the package (usePackagePermissions().of(pkg).canDelete).
  canDelete: (pkg: PackageResponse) => boolean;
  // Whether the user may publish the package into some distribution
  // (usePackagePermissions().of(pkg).canPublish).
  canPublish: (pkg: PackageResponse) => boolean;
} & Partial<Pick<DataTableSearchProps, "filterState" | "onFilterStateChange">>;

// The Packages tab of a repository's page: the repository's packages that the actor may read, in
// the API's order (by name, then the newest version first, then by architecture), which the route's
// loader has loaded into repositoryPackagesCollection, with a search by name and a filter for the
// packages in no distribution, but without grouping or display options. The filter hides where the
// actor may read the distributions of none of the packages. filterState and onFilterStateChange
// control the search and the filter, as the URL does; without them, the table keeps both itself.
// Each row links to its package's page. The user deletes packages, one or the selected ones, after
// a confirmation, where canDelete allows it, and publishes the selected ones into a distribution, where
// canPublish allows it (usePublishAction); without a package that may be deleted or published, the
// rows aren't selectable. Upload, in the toolbar and the empty state where canUpload allows it, opens the
// dialog that uploads one (UploadPackageDialog).
export function PackagesTab({
  repositoryId,
  format,
  canUpload,
  canReadDistributions,
  canDelete,
  canPublish,
  filterState,
  onFilterStateChange,
}: PackagesTabProps) {
  const live = useLiveQuery((q) =>
    q.from({ pkg: repositoryPackagesCollection(repositoryId) }).orderBy(({ pkg }) => pkg.position),
  );
  const { data: packages, isLoading } = live;
  const loadFailure = loadFailureOf(live);
  const deletePackages = useDeletePackages(repositoryId);
  const { bulkActions, dialog: publishDialog } = usePublishAction({
    repositoryId,
    packages,
    canPublish,
    canReadDistributions,
  });
  const canDeleteSome = packages.some(canDelete);
  const canFilterPublication = packages.some((pkg) => pkg.distributions !== undefined);
  const [isUploading, setUploading] = useState(false);
  const openUpload = () => {
    setUploading(true);
  };

  return (
    <div className={styles.list}>
      <DataTable
        label={m.packages()}
        columns={canFilterPublication ? packageColumnsWithPublication : packageColumns}
        rows={packages}
        isLoading={isLoading}
        loadFailure={loadFailure}
        getRowId={(pkg) => pkg.id}
        getRowHref={(pkg) =>
          routeHref("/repositories/$id/packages/$packageId", {
            id: repositoryId,
            packageId: pkg.id,
          })
        }
        filterState={filterState}
        onFilterStateChange={onFilterStateChange}
        hasDisplayOptions={false}
        bulkActions={bulkActions}
        onDelete={
          canDeleteSome
            ? async (selected) => {
                await deletePackages(selected);
              }
            : undefined
        }
        canDelete={canDelete}
        deleteText={deleteText}
        toolbarActions={
          canUpload && (
            <Button icon={IconUpload} onPress={openUpload}>
              {m.packageUpload()}
            </Button>
          )
        }
        emptyState={
          <DataTableEmptyState icon={IconPackage} message={m.packagesEmpty()}>
            {canUpload && (
              <Button variant="secondary" onPress={openUpload}>
                {m.packageUpload()}
              </Button>
            )}
          </DataTableEmptyState>
        }
      />
      {publishDialog}
      {canUpload && (
        <UploadPackageDialog
          repositoryId={repositoryId}
          format={format}
          canReadDistributions={canReadDistributions}
          isOpen={isUploading}
          onOpenChange={setUploading}
        />
      )}
    </div>
  );
}
