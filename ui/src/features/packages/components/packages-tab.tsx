import IconPackage from "@tabler/icons-react/icons/IconPackage";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { useLiveQuery } from "@tanstack/react-db";

import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { repositoryPackagesCollection } from "@/features/packages/api/repository-packages-collection.ts";
import { packageColumns } from "@/features/packages/components/package-columns.tsx";
import { useDeletePackages } from "@/features/packages/hooks/use-delete-packages.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableDeleteText } from "@/components/ui/data-table";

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
  // Whether the user may delete the package (usePackagePermissions().of(pkg).canDelete).
  canDelete: (pkg: PackageResponse) => boolean;
};

// The Packages tab of a repository's page: the repository's packages that the actor may read, in
// the API's order (by name, then the newest version first, then by architecture), which the route's
// loader has loaded into repositoryPackagesCollection, with a search by name but without filters,
// grouping or display options. The user deletes packages, one or the selected ones, after a
// confirmation, where canDelete allows it; without a package that may be deleted, the rows aren't
// selectable.
export function PackagesTab({ repositoryId, canDelete }: PackagesTabProps) {
  const { data: packages, isLoading } = useLiveQuery((q) =>
    q.from({ pkg: repositoryPackagesCollection(repositoryId) }).orderBy(({ pkg }) => pkg.position),
  );
  const deletePackages = useDeletePackages(repositoryId);
  const canDeleteSome = packages.some(canDelete);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.packages()}
        columns={packageColumns}
        rows={packages}
        isLoading={isLoading}
        getRowId={(pkg) => pkg.id}
        hasDisplayOptions={false}
        onDelete={
          canDeleteSome
            ? async (selected) => {
                await deletePackages(selected);
              }
            : undefined
        }
        canDelete={canDelete}
        deleteText={deleteText}
        emptyState={<DataTableEmptyState icon={IconPackage} message={m.packagesEmpty()} />}
      />
    </div>
  );
}
