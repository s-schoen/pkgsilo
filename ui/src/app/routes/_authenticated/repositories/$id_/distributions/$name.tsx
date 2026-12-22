import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { prefetchDistributionPackages } from "@/features/packages/api/distribution-packages-query.ts";
import { DistributionPageWithPackages } from "@/features/packages/components/distribution-page-with-packages.tsx";
import { distributionPackagesTabId } from "@/features/packages/hooks/use-distribution-packages-tab.tsx";
import { prefetchDistributionIndex } from "@/features/repositories/api/distribution-index-query.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { prefetchRepositoryDistribution } from "@/features/repositories/api/repository-distribution-query.ts";
import { preloadRepositoryDistributions } from "@/features/repositories/api/repository-distributions-collection.ts";
import { distributionTabs } from "@/features/repositories/utils/repository-tabs.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// The selected tab, by the ids of the page's own tabs and of the tab that the packages feature
// adds; a malformed one is dropped, which selects the first visible tab.
const searchSchema = z.object({
  tab: z
    .enum([distributionPackagesTabId, ...distributionTabs])
    .optional()
    .catch(undefined),
});

// A distribution's page, with its repository, the distribution itself, the repository's
// distributions where the actor may read them, which its delete goes through, its packages where
// the actor may read packages, its current index, the signing keys that resolve the key that
// signed it, and the identities that resolve who created it. It isn't nested in
// the repository's page ($id_), which renders no outlet. A distribution or a repository that isn't
// there, since it doesn't exist or the actor can't read it, is a page that doesn't exist, which
// DistributionPage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id_/distributions/$name")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(repositoriesCollection))
        // The repository's allowedActions tell whether the actor may read its distributions.
        .then(async () => preloadRepositoryDistributions(context.dbClient, params.id)),
      prefetchRepositoryDistribution(context.queryClient, params.id, params.name),
      loadCollection(context.dbClient.collection(identitiesCollection)),
      loadCollection(context.dbClient.collection(signingKeysCollection)),
      prefetchDistributionIndex(context.queryClient, params.id, params.name),
      prefetchDistributionPackages(context.queryClient, params.id, params.name),
    ]);
  },
  component: DistributionPageWithPackages,
  notFoundComponent: NotFound,
});
