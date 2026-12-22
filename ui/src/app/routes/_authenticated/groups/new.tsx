import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { NewGroupPage } from "@/features/groups/components/new-group-page.tsx";
import { groupCreateActions } from "@/features/groups/hooks/use-group-permissions.ts";
import { requirePermission } from "@/features/permissions/utils/require-permission.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// A static segment wins over $id, so /groups/new is this page, not a group's. Without the create of
// every field that the page sends, the rule of useGroupPermissions' canCreate, it's a page that
// doesn't exist, which its own notFoundComponent renders in the app's frame.
export const Route = createFileRoute("/_authenticated/groups/new")({
  beforeLoad: async ({ context }) => {
    await requirePermission(context.queryClient, groupCreateActions);
  },
  loader: async ({ context }) => {
    await loadCollection(context.dbClient.collection(groupsCollection));
  },
  component: NewGroupPage,
  notFoundComponent: NotFound,
});
