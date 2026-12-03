import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { requirePermission } from "@/features/permissions/utils/require-permission.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { NewRepositoryPage } from "@/features/repositories/components/new-repository-page.tsx";
import { repositoryCreateActions } from "@/features/repositories/hooks/use-repository-permissions.ts";

// A static segment wins over $id, so /repositories/new is this page, not a repository's. Without
// the create of every field that a new repository needs, the rule of useRepositoryPermissions'
// canCreate, it's a page that doesn't exist, which its own notFoundComponent renders in the app's
// frame.
export const Route = createFileRoute("/_authenticated/repositories/new")({
  beforeLoad: async ({ context }) => {
    await requirePermission(context.queryClient, repositoryCreateActions);
  },
  loader: async ({ context }) => {
    await context.dbClient.collection(repositoriesCollection).preload();
  },
  component: NewRepositoryPage,
  notFoundComponent: NotFound,
});
