import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { preloadRepositoryDistributions } from "@/features/repositories/api/repository-distributions-collection.ts";
import { RepositoryPage } from "@/features/repositories/components/repository-page.tsx";
import { repositoryTabs } from "@/features/repositories/utils/repository-tabs.ts";

// The selected tab; a malformed one is dropped, which selects the first.
const searchSchema = z.object({
  tab: z.enum(repositoryTabs).optional().catch(undefined),
});

// A repository's page, with the identities that resolve who created and changed it and its
// distributions, and its distributions where the actor may read them. A repository that isn't in
// the collection, since it doesn't exist or the actor can't read it, is a page that doesn't exist,
// which RepositoryPage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      context.dbClient
        .collection(repositoriesCollection)
        .preload()
        // The repository's allowedActions tell whether the actor may read its distributions.
        .then(async () => preloadRepositoryDistributions(context.dbClient, params.id)),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: RepositoryPage,
  notFoundComponent: NotFound,
});
