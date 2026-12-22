import { createFileRoute } from "@tanstack/react-router";

import { dataTableSearchSchema } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { PoliciesPage } from "@/features/policies/components/policies-page.tsx";
import { POLICY_FILTERS } from "@/features/policies/components/policy-columns.tsx";
import { loadCollection } from "@/lib/load-collection.ts";

// The policies and the identities that resolve their creators.
export const Route = createFileRoute("/_authenticated/policies/")({
  validateSearch: dataTableSearchSchema({ filters: POLICY_FILTERS }),
  loader: async ({ context }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(policiesCollection)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
    ]);
  },
  component: PoliciesPage,
});
