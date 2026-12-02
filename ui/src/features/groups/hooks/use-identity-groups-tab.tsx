import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";

import { IdentityGroupsTab } from "@/features/groups/components/identity-groups-tab.tsx";
import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { m } from "@/paraglide/messages.js";

import type { ExtraIdentityTab } from "@/features/identities/utils/identity-tabs.ts";

// The id of the Groups tab, which the identity page's ?tab= names.
export const identityGroupsTabId = "groups";

// The Groups tab of an identity's page, for the identity page's extra tabs: it shows where the
// actor may read memberships (useGroupPermissions().canReadMemberships), since the groups that an
// identity is a member of are those whose members the actor may read.
export function useIdentityGroupsTab(identityId: string): ExtraIdentityTab {
  const { canReadMemberships } = useGroupPermissions();
  return {
    id: identityGroupsTabId,
    label: m.groups(),
    icon: IconUsersGroup,
    isVisible: canReadMemberships,
    panel: <IdentityGroupsTab identityId={identityId} />,
  };
}
