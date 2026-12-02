import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// The creates of the fields that a new policy needs: creating one needs them all. The route of
// /policies/new guards with them too (requirePermission).
export const policyCreateActions = [
  "policy:create:name",
  "policy:create:source",
] as const satisfies ReadonlyArray<Action>;

// What the signed-in identity may do to one policy.
export type PolicyPermissions = {
  canDelete: boolean;
  canEdit: { name: boolean; source: boolean };
};

// What the signed-in identity may do with policies, as named booleans for the JSX: canList, to open
// the policies list (the action that the navigation's Policies entry checks too), canCreate, and
// of(policy) for one policy, from its allowedActions. It's the only place with the policy action
// strings.
export function usePolicyPermissions() {
  const { can } = usePermissions();

  const canList = can("policy:read");
  const canCreate = policyCreateActions.every((action) => can(action));
  const of = useCallback(
    (policy: PolicyResponse): PolicyPermissions => ({
      canDelete: allows(policy, "policy:delete"),
      canEdit: {
        name: allows(policy, "policy:update:name"),
        source: allows(policy, "policy:update:source"),
      },
    }),
    [],
  );

  return { canList, canCreate, of };
}
