import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { prefetchDistributionPackages } from "@/features/packages/api/distribution-packages-query.ts";
import { DistributionPageWithPackages } from "@/features/packages/components/distribution-page-with-packages.tsx";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { prefetchRepositoryDistribution } from "@/features/repositories/api/repository-distribution-query.ts";
import { preloadRepositoryDistributions } from "@/features/repositories/api/repository-distributions-collection.ts";

// A distribution's page, with its repository, the distribution itself, the repository's
// distributions where the actor may read them, which its delete goes through, its packages where
// the actor may read packages, and the identities that resolve who created it. It isn't nested in
// the repository's page ($id_), which renders no outlet. A distribution or a repository that isn't
// there, since it doesn't exist or the actor can't read it, is a page that doesn't exist, which
// DistributionPage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id_/distributions/$name")({
  loader: async ({ context, params }) => {
    await Promise.all([
      context.dbClient
        .collection(repositoriesCollection)
        .preload()
        // The repository's allowedActions tell whether the actor may read its distributions.
        .then(async () => preloadRepositoryDistributions(context.dbClient, params.id)),
      prefetchRepositoryDistribution(context.queryClient, params.id, params.name),
      context.dbClient.collection(identitiesCollection).preload(),
      prefetchDistributionPackages(context.queryClient, params.id, params.name),
    ]);
  },
  component: DistributionPageWithPackages,
  notFoundComponent: NotFound,
});
