import IconPackage from "@tabler/icons-react/icons/IconPackage";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { useCallback } from "react";

import { DistributionPackages } from "@/features/packages/components/distribution-packages.tsx";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ExtraRepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";

// The id of the Packages tab, which the distribution page's ?tab= names.
export const distributionPackagesTabId = "packages";

// The Packages tab of a distribution's page, for the distribution page's extra tabs: the packages
// published in it, where the actor may read packages (usePackagePermissions().canRead), which it
// unpublishes, and promotes into the repository's other distributions, where their allowedActions
// allow it. Whether the actor may read those distributions tells the repository, from
// repositoriesCollection, which the route's loader has loaded.
export function useDistributionPackagesTab(
  repositoryId: string,
  distribution: string,
): ExtraRepositoryTab {
  const { canRead, of } = usePackagePermissions();
  const repositoryPermissions = useRepositoryPermissions();
  const { data: repository } = useLiveQuery((q) =>
    q
      .from({ repository: repositoriesCollection })
      .where(({ repository: row }) => eq(row.id, repositoryId))
      .findOne(),
  );
  const canUnpublish = useCallback((pkg: PackageResponse) => of(pkg).canUnpublish, [of]);
  const canPublish = useCallback((pkg: PackageResponse) => of(pkg).canPublish, [of]);
  return {
    id: distributionPackagesTabId,
    label: m.packages(),
    icon: IconPackage,
    isVisible: canRead,
    panel: (
      <DistributionPackages
        repositoryId={repositoryId}
        distribution={distribution}
        canUnpublish={canUnpublish}
        canPublish={canPublish}
        canReadDistributions={
          repository !== undefined && repositoryPermissions.of(repository).canReadDistributions
        }
      />
    ),
  };
}
