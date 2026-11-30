import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { GroupPage } from "@/features/groups/components/group-page.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";

// A group's page, with the identities that resolve who created and changed it. A group that isn't
// in the collection, since it doesn't exist or the actor can't read it, is a page that doesn't
// exist, which GroupPage renders.
export const Route = createFileRoute("/_authenticated/groups/$id")({
  loader: async ({ context }) => {
    await Promise.all([
      context.dbClient.collection(groupsCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: GroupPage,
  notFoundComponent: NotFound,
});
