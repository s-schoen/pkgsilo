import IconPackage from "@tabler/icons-react/icons/IconPackage";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi } from "@tanstack/react-router";
import { useCallback } from "react";

import { useDataTableSearch } from "@/components/ui/data-table";
import { PACKAGE_FILTERS } from "@/features/packages/components/package-columns.tsx";
import { PackagesTab } from "@/features/packages/components/packages-tab.tsx";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ExtraRepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";

const route = getRouteApi("/_authenticated/repositories/$id");

// The id of the Packages tab, which the repository page's ?tab= names.
export const repositoryPackagesTabId = "packages";

// The Packages tab of a repository's page, for the repository page's extra tabs: it shows where the
// actor may read packages (usePackagePermissions().canRead), deletes and publishes the packages whose
// allowedActions allow it, and uploads where the actor may create packages, offering the
// repository's format and, where the actor may read them, its distributions, from
// repositoriesCollection, which the route's loader has loaded. Its search and its
// filter live in the URL of the repository's page.
export function useRepositoryPackagesTab(repositoryId: string): ExtraRepositoryTab {
  const { canRead, canCreate, of } = usePackagePermissions();
  const repositoryPermissions = useRepositoryPermissions();
  const { data: repository } = useLiveQuery((q) =>
    q
      .from({ repository: repositoriesCollection })
      .where(({ repository: row }) => eq(row.id, repositoryId))
      .findOne(),
  );
  const { filterState, onFilterStateChange } = useDataTableSearch(route, {
    filters: PACKAGE_FILTERS,
  });
  const canDelete = useCallback((pkg: PackageResponse) => of(pkg).canDelete, [of]);
  const canPublish = useCallback((pkg: PackageResponse) => of(pkg).canPublish, [of]);
  return {
    id: repositoryPackagesTabId,
    label: m.packages(),
    icon: IconPackage,
    isVisible: canRead,
    panel: (
      <PackagesTab
        repositoryId={repositoryId}
        format={repository?.format}
        canUpload={canCreate}
        canReadDistributions={
          repository !== undefined && repositoryPermissions.of(repository).canReadDistributions
        }
        canDelete={canDelete}
        canPublish={canPublish}
        filterState={filterState}
        onFilterStateChange={onFilterStateChange}
      />
    ),
  };
}
