import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { preloadGroupMembers } from "@/features/groups/api/group-members-collection.ts";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { GroupPage } from "@/features/groups/components/group-page.tsx";
import { groupTabs } from "@/features/groups/utils/group-tabs.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// The selected tab; a malformed one is dropped, which selects the first.
const searchSchema = z.object({
  tab: z.enum(groupTabs).optional().catch(undefined),
});

// A group's page, with the identities that resolve who created and changed it and name its members,
// and its members where the actor may read them. A group that isn't in the collection, since it
// doesn't exist or the actor can't read it, is a page that doesn't exist, which GroupPage renders.
export const Route = createFileRoute("/_authenticated/groups/$id")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(groupsCollection))
        // The group's allowedActions tell whether the actor may read its members.
        .then(async () => preloadGroupMembers(context.dbClient, params.id)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
    ]);
  },
  component: GroupPage,
  notFoundComponent: NotFound,
});
