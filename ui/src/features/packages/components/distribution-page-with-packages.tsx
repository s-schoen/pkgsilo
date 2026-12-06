import { getRouteApi } from "@tanstack/react-router";
import { useCallback } from "react";

import { DistributionPackages } from "@/features/packages/components/distribution-packages.tsx";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { DistributionPage } from "@/features/repositories/components/distribution-page.tsx";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

const route = getRouteApi("/_authenticated/repositories/$id_/distributions/$name");

// A distribution's page with its packages, which the packages feature provides, where the actor may
// read packages: the repositories feature takes them as the page's children, so it never imports
// this feature. The route renders this page.
export function DistributionPageWithPackages() {
  const { id, name } = route.useParams();
  const { canRead, of } = usePackagePermissions();
  const canUnpublish = useCallback((pkg: PackageResponse) => of(pkg).canUnpublish, [of]);

  return (
    <DistributionPage>
      {canRead && (
        <DistributionPackages repositoryId={id} distribution={name} canUnpublish={canUnpublish} />
      )}
    </DistributionPage>
  );
}
