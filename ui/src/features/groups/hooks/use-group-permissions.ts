import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// The creates of the fields that a new group needs: creating one needs them all. The route of
// /groups/new guards with them too (requirePermission).
export const groupCreateActions = ["group:create:name"] as const satisfies ReadonlyArray<Action>;

// Whether the signed-in identity may read the group's members, for the route's loader, which loads
// them only then (preloadGroupMembers); the JSX takes of(group).canReadMembers.
export function canReadGroupMembers(group: GroupResponse): boolean {
  return allows(group, "group:readMembers");
}

// What the signed-in identity may do to one group.
export type GroupPermissions = {
  canDelete: boolean;
  canEdit: { name: boolean };
  canReadMembers: boolean;
  canAddMember: boolean;
  canRemoveMember: boolean;
  // Whether the group's page shows its Members tab, which it does to an actor that may read or add
  // members.
  canViewMembers: boolean;
};

// What the signed-in identity may do with groups, as named booleans for the JSX: canList, to open
// the groups list (the action that the navigation's Groups entry checks too), canCreate, and
// of(group) for one group, from its allowedActions. It's the only place with the group action
// strings.
export function useGroupPermissions() {
  const { can } = usePermissions();

  const canList = can("group:read");
  const canCreate = groupCreateActions.every((action) => can(action));
  const of = useCallback(
    (group: GroupResponse): GroupPermissions => ({
      canDelete: allows(group, "group:delete"),
      canEdit: { name: allows(group, "group:update:name") },
      canReadMembers: canReadGroupMembers(group),
      canAddMember: allows(group, "group:addMember"),
      canRemoveMember: allows(group, "group:removeMember"),
      canViewMembers: canReadGroupMembers(group) || allows(group, "group:addMember"),
    }),
    [],
  );

  return { canList, canCreate, of };
}
