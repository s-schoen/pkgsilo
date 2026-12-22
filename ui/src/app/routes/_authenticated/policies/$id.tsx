import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { PolicyPage } from "@/features/policies/components/policy-page.tsx";
import { loadCollection } from "@/lib/load-collection.ts";

// A policy's page, with the identities that resolve who created and changed it. A policy that
// isn't in the collection, since it doesn't exist or the actor can't read it, is a page that
// doesn't exist, which PolicyPage renders.
export const Route = createFileRoute("/_authenticated/policies/$id")({
  loader: async ({ context }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(policiesCollection)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
    ]);
  },
  component: PolicyPage,
  notFoundComponent: NotFound,
});
