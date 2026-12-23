import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// Reading packages, in the permissions list without owner: whether a repository's page shows its
// Packages tab, and whether the route's loader loads its packages (preloadRepositoryPackages). It
// errs toward yes, since a policy may allow it for some repositories only: the API then lists none.
export const packageReadAction = "package:read" satisfies Action;

// Uploading a package, in the permissions list without owner. The API decides it on the package
// that the file describes, so the list errs toward yes.
const packageCreateAction = "package:create" satisfies Action;

// Reading a package's dependencies, from its allowedActions: whether its page lists them.
const readDependenciesAction = "package:readDependencies" satisfies Action;

// Whether the signed-in identity may read the package's dependencies, for the route's loader, which
// loads them only then (prefetchPackageDependencies); the JSX takes of(package).canReadDependencies.
export function canReadPackageDependencies(pkg: PackageResponse): boolean {
  return allows(pkg, readDependenciesAction);
}

// What the signed-in identity may do to one package. A package never changes, so there's nothing to
// edit; publish and unpublish are allowed for at least one distribution, which the API still
// decides per distribution.
export type PackagePermissions = {
  canDelete: boolean;
  canReadDependencies: boolean;
  canDownload: boolean;
  canPublish: boolean;
  canUnpublish: boolean;
};

// What the signed-in identity may do with packages, as named booleans for the JSX: canRead, whether
// a repository's page shows its packages, canCreate, whether it offers an upload, and of(package)
// for one package, from its allowedActions. It's the only place with the package action strings.
export function usePackagePermissions() {
  const { can } = usePermissions();

  const canRead = can(packageReadAction);
  const canCreate = can(packageCreateAction);
  const of = useCallback(
    (pkg: PackageResponse): PackagePermissions => ({
      canDelete: allows(pkg, "package:delete"),
      canReadDependencies: canReadPackageDependencies(pkg),
      canDownload: allows(pkg, "package:download"),
      canPublish: allows(pkg, "package:publish"),
      canUnpublish: allows(pkg, "package:unpublish"),
    }),
    [],
  );

  return { canRead, canCreate, of };
}
