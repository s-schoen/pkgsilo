import { createFileRoute } from "@tanstack/react-router";

import { dataTableSearchSchema } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { RepositoriesPage } from "@/features/repositories/components/repositories-page.tsx";
import { REPOSITORY_FILTERS } from "@/features/repositories/components/repository-columns.tsx";

// The repositories and the identities that resolve their creators.
export const Route = createFileRoute("/_authenticated/repositories/")({
  validateSearch: dataTableSearchSchema({ filters: REPOSITORY_FILTERS }),
  loader: async ({ context }) => {
    await Promise.all([
      context.dbClient.collection(repositoriesCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: RepositoriesPage,
});
