import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { preloadAPIKeys } from "@/features/identities/api/api-keys-collection.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { preloadPassword } from "@/features/identities/api/password-query.ts";
import { IdentityPage } from "@/features/identities/components/identity-page.tsx";
import { identityTabs } from "@/features/identities/utils/identity-tabs.ts";

// The selected tab; a malformed one is dropped, which selects the first.
const searchSchema = z.object({
  tab: z.enum(identityTabs).optional().catch(undefined),
});

// An identity that the API doesn't find is a page that doesn't exist (preloadPassword), which its
// own notFoundComponent renders in the app's frame.
export const Route = createFileRoute("/_authenticated/identities/$id")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      context.dbClient.collection(identitiesCollection).preload(),
      preloadPassword(context.queryClient, params.id),
      preloadAPIKeys(context.queryClient, context.dbClient, params.id),
    ]);
  },
  component: IdentityPage,
  notFoundComponent: NotFound,
});
