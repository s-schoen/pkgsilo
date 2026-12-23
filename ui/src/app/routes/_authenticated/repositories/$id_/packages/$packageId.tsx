import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { prefetchPackageDependencies } from "@/features/packages/api/package-dependencies-query.ts";
import { preloadRepositoryPackages } from "@/features/packages/api/repository-packages-collection.ts";
import { PackagePage } from "@/features/packages/components/package-page.tsx";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { preloadRepositoryDistributions } from "@/features/repositories/api/repository-distributions-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// A package's page, with its repository, the repository's packages where the actor may read
// packages, its distributions where the actor may read them, which Publish offers, the package's
// dependencies where the actor may read them, and the identities that resolve who uploaded it. It
// isn't nested in the repository's page ($id_), which renders no outlet. A package or a repository
// that isn't there, since it doesn't exist or the actor can't read it, is a page that doesn't exist,
// which PackagePage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id_/packages/$packageId")({
  loader: async ({ context, params }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(repositoriesCollection))
        // The repository's allowedActions tell whether the actor may read its distributions.
        .then(async () => preloadRepositoryDistributions(context.dbClient, params.id)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
      preloadRepositoryPackages(context.queryClient, context.dbClient, params.id)
        // The package's allowedActions tell whether the actor may read its dependencies.
        .then(() => {
          prefetchPackageDependencies(
            context.queryClient,
            context.dbClient,
            params.id,
            params.packageId,
          );
        }),
    ]);
  },
  component: PackagePage,
  notFoundComponent: NotFound,
});
