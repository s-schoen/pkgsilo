import IconPackage from "@tabler/icons-react/icons/IconPackage";
import { useCallback } from "react";

import { DistributionPackages } from "@/features/packages/components/distribution-packages.tsx";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ExtraRepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";

// The id of the Packages tab, which the distribution page's ?tab= names.
export const distributionPackagesTabId = "packages";

// The Packages tab of a distribution's page, for the distribution page's extra tabs: the packages
// published in it, where the actor may read packages (usePackagePermissions().canRead), which it
// unpublishes where their allowedActions allow it.
export function useDistributionPackagesTab(
  repositoryId: string,
  distribution: string,
): ExtraRepositoryTab {
  const { canRead, of } = usePackagePermissions();
  const canUnpublish = useCallback((pkg: PackageResponse) => of(pkg).canUnpublish, [of]);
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
      />
    ),
  };
}
