import { createFileRoute } from "@tanstack/react-router";

import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { preloadPassword } from "@/features/identities/api/password-query.ts";
import { IdentityPage } from "@/features/identities/components/identity-page.tsx";

export const Route = createFileRoute("/_authenticated/identities/$id")({
  loader: async ({ context, params }) => {
    await Promise.all([
      context.dbClient.collection(identitiesCollection).preload(),
      preloadPassword(context.queryClient, params.id),
    ]);
  },
  component: IdentityPage,
});
