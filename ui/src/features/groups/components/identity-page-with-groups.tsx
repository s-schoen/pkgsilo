import { getRouteApi } from "@tanstack/react-router";

import { useIdentityGroupsTab } from "@/features/groups/hooks/use-identity-groups-tab.tsx";
import { IdentityPage } from "@/features/identities/components/identity-page.tsx";

const route = getRouteApi("/_authenticated/identities/$id");

// An identity's page with the Groups tab, which the groups feature provides: the identities feature
// takes the tab as an extra tab, so it never imports this feature. The route renders this page.
export function IdentityPageWithGroups() {
  const { id } = route.useParams();
  const groupsTab = useIdentityGroupsTab(id);
  return <IdentityPage extraTabs={[groupsTab]} />;
}
