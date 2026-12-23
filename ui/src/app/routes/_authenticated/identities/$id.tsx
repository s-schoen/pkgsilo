import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { preloadIdentityGroups } from "@/features/groups/api/identity-groups-collection.ts";
import { IdentityPageWithGroups } from "@/features/groups/components/identity-page-with-groups.tsx";
import { identityGroupsTabId } from "@/features/groups/hooks/use-identity-groups-tab.tsx";
import { preloadAPIKeys } from "@/features/identities/api/api-keys-collection.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { preloadPassword } from "@/features/identities/api/password-query.ts";
import { preloadSessions } from "@/features/identities/api/sessions-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// The selected tab, by the ids of the page's own tabs and of the tabs that the features add; a
// malformed one is dropped, which selects the first visible tab.
const searchSchema = z.object({
  tab: z.enum(["api-keys", "sessions", identityGroupsTabId]).optional().catch(undefined),
});

// An identity that the API doesn't find is a page that doesn't exist (preloadPassword), which its
// own notFoundComponent renders in the app's frame.
export const Route = createFileRoute("/_authenticated/identities/$id")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(identitiesCollection)),
      preloadPassword(context.queryClient, params.id),
      preloadAPIKeys(context.queryClient, context.dbClient, params.id),
      preloadSessions(context.queryClient, context.dbClient, params.id),
      preloadIdentityGroups(context.queryClient, context.dbClient, params.id),
    ]);
  },
  component: IdentityPageWithGroups,
  notFoundComponent: NotFound,
});
