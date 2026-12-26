import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// The creates of the fields that a new repository needs: creating one needs them all. The route of
// /repositories/new guards with them too (requirePermission). The description is optional: without
// its create, the page leaves its input out.
export const repositoryCreateActions = [
  "repository:create:name",
  "repository:create:format",
] as const satisfies ReadonlyArray<Action>;

// Reading a repository's distributions, from its allowedActions: whether its page lists them.
const readDistributionsAction = "repository:readDistributions" satisfies Action;

// Whether the signed-in identity may read the repository's distributions, for the route's loader,
// which loads them only then (preloadRepositoryDistributions); the JSX takes
// of(repository).canReadDistributions.
export function canReadRepositoryDistributions(repository: RepositoryResponse): boolean {
  return allows(repository, readDistributionsAction);
}

// What the signed-in identity may do to one repository. Its name and format are fixed at creation,
// so only the description and the signing key can be edited. Linking a key also needs that key's
// use, which the keys that the select offers tell (useUsableSigningKeys); unlinking needs only
// canEdit.signingKeyId.
export type RepositoryPermissions = {
  canDelete: boolean;
  canEdit: { description: boolean; signingKeyId: boolean };
  canReadDistributions: boolean;
  canCreateDistribution: boolean;
  // Whether the actor may change the limit of versions of the repository's distributions, and set
  // one on a new distribution.
  canUpdateDistribution: boolean;
  canDeleteDistribution: boolean;
  // Whether package clients of the actor may read some distribution of the repository, which a
  // distribution's page shows the setup of (repository:pull).
  canPull: boolean;
  // Whether the repository's page shows its Distributions tab, which it does to an actor that may
  // read or create distributions.
  canViewDistributions: boolean;
};

// What the signed-in identity may do with repositories, as named booleans for the JSX: canList, to
// open the repositories list (the action that the navigation's Repositories entry checks too),
// canCreate, canCreateDescription and canCreateSigningKey, whether a new repository may have a
// description or a signing key, whose inputs hide otherwise, and
// of(repository) for one repository, from its allowedActions. It's the only place with the
// repository action strings.
export function useRepositoryPermissions() {
  const { can } = usePermissions();

  const canList = can("repository:read");
  const canCreate = repositoryCreateActions.every((action) => can(action));
  const canCreateDescription = can("repository:create:description");
  const canCreateSigningKey = can("repository:create:signingKeyId");
  const of = useCallback(
    (repository: RepositoryResponse): RepositoryPermissions => ({
      canDelete: allows(repository, "repository:delete"),
      canEdit: {
        description: allows(repository, "repository:update:description"),
        signingKeyId: allows(repository, "repository:update:signingKeyId"),
      },
      canReadDistributions: canReadRepositoryDistributions(repository),
      canCreateDistribution: allows(repository, "repository:createDistribution"),
      canUpdateDistribution: allows(repository, "repository:updateDistribution"),
      canDeleteDistribution: allows(repository, "repository:deleteDistribution"),
      canPull: allows(repository, "repository:pull"),
      canViewDistributions:
        canReadRepositoryDistributions(repository) ||
        allows(repository, "repository:createDistribution"),
    }),
    [],
  );

  return { canList, canCreate, canCreateDescription, canCreateSigningKey, of };
}
