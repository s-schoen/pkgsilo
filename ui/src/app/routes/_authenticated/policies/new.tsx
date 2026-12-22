import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { requirePermission } from "@/features/permissions/utils/require-permission.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { NewPolicyPage } from "@/features/policies/components/new-policy-page.tsx";
import { policyCreateActions } from "@/features/policies/hooks/use-policy-permissions.ts";
import { loadCollection } from "@/lib/load-collection.ts";

// A static segment wins over $id, so /policies/new is this page, not a policy's. Without the create
// of every field that the page sends, the rule of usePolicyPermissions' canCreate, it's a page that
// doesn't exist, which its own notFoundComponent renders in the app's frame.
export const Route = createFileRoute("/_authenticated/policies/new")({
  beforeLoad: async ({ context }) => {
    await requirePermission(context.queryClient, policyCreateActions);
  },
  loader: async ({ context }) => {
    await loadCollection(context.dbClient.collection(policiesCollection));
  },
  component: NewPolicyPage,
  notFoundComponent: NotFound,
});
