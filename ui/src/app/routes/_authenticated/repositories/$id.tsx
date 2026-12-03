import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { RepositoryPage } from "@/features/repositories/components/repository-page.tsx";

// A repository's page, with the identities that resolve who created and changed it. A repository
// that isn't in the collection, since it doesn't exist or the actor can't read it, is a page that
// doesn't exist, which RepositoryPage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id")({
  loader: async ({ context }) => {
    await Promise.all([
      context.dbClient.collection(repositoriesCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: RepositoryPage,
  notFoundComponent: NotFound,
});
