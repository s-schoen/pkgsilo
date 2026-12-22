import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod/v4";

import { NotFound } from "@/components/errors/not-found.tsx";
import { dataTableSearchSchema } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { preloadRepositoryPackages } from "@/features/packages/api/repository-packages-collection.ts";
import {
  PACKAGE_FILTERS,
  publicationFilters,
} from "@/features/packages/components/package-columns.tsx";
import { RepositoryPageWithPackages } from "@/features/packages/components/repository-page-with-packages.tsx";
import { repositoryPackagesTabId } from "@/features/packages/hooks/use-repository-packages-tab.tsx";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { preloadRepositoryDistributions } from "@/features/repositories/api/repository-distributions-collection.ts";
import { repositoryTabs } from "@/features/repositories/utils/repository-tabs.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// The selected tab, by the ids of the page's own tabs and of the tabs that the features add; a
// malformed one is dropped, which selects the first visible tab. The Packages tab adds its search (q)
// and its filter (publication), whose malformed value is dropped too.
const { q } = dataTableSearchSchema({ filters: PACKAGE_FILTERS }).shape;
const searchSchema = z.object({
  q,
  publication: z.enum(publicationFilters).optional().catch(undefined),
  tab: z
    .enum([repositoryPackagesTabId, ...repositoryTabs])
    .optional()
    .catch(undefined),
});

// A repository's page, with the identities that resolve who created and changed it and its
// distributions, the signing keys that resolve the key that signs it and that it may link, its packages where the actor may read packages, and its distributions where the
// actor may read them. A repository that isn't in the collection, since it doesn't exist or the
// actor can't read it, is a page that doesn't exist, which RepositoryPage renders.
export const Route = createFileRoute("/_authenticated/repositories/$id")({
  validateSearch: searchSchema,
  loader: async ({ context, params }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(repositoriesCollection))
        // The repository's allowedActions tell whether the actor may read its distributions.
        .then(async () => preloadRepositoryDistributions(context.dbClient, params.id)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
      loadCollection(context.dbClient.collection(signingKeysCollection)),
      preloadRepositoryPackages(context.queryClient, context.dbClient, params.id),
    ]);
  },
  component: RepositoryPageWithPackages,
  notFoundComponent: NotFound,
});
