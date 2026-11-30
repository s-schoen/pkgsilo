import { createFileRoute } from "@tanstack/react-router";

import { dataTableSearchSchema } from "@/components/ui/data-table";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { GROUP_FILTERS } from "@/features/groups/components/group-columns.tsx";
import { GroupsPage } from "@/features/groups/components/groups-page.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";

// The groups and the identities that resolve their creators.
export const Route = createFileRoute("/_authenticated/groups/")({
  validateSearch: dataTableSearchSchema({ filters: GROUP_FILTERS }),
  loader: async ({ context }) => {
    await Promise.all([
      context.dbClient.collection(groupsCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: GroupsPage,
});
