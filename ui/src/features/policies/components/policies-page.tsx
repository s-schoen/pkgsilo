import IconShieldLock from "@tabler/icons-react/icons/IconShieldLock";
import { useLiveQuery } from "@tanstack/react-db";
import { getRouteApi } from "@tanstack/react-router";
import { useMemo } from "react";

import { PageHeader } from "@/components/layouts/page-header.tsx";
import { DataTable, DataTableEmptyState, useDataTableSearch } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import {
  POLICY_FILTERS,
  policyColumns,
  policyGroupingOptions,
} from "@/features/policies/components/policy-columns.tsx";
import { useDeletePolicies } from "@/features/policies/hooks/use-delete-policies.ts";
import { usePolicyPermissions } from "@/features/policies/hooks/use-policy-permissions.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DataTableSearchDefaults } from "@/components/ui/data-table";

const route = getRouteApi("/_authenticated/policies/");

// Ordered by name, until the user picks another order.
const defaults: DataTableSearchDefaults = { sorting: [{ id: "name", desc: false }] };

// The list of policies, at /policies: every policy the actor may read, which the route's loader has
// loaded into policiesCollection, with their creators from identitiesCollection. Its search,
// filter, order and grouping live in the URL. The user deletes the selected ones, as far as the
// actor may (usePolicyPermissions). A row links to its policy's page.
export function PoliciesPage() {
  const { data: policies, isLoading } = useLiveQuery((q) => q.from({ policy: policiesCollection }));
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const search = useDataTableSearch(route, { filters: POLICY_FILTERS, defaults });
  const deletePolicies = useDeletePolicies();
  const { of } = usePolicyPermissions();

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => policyColumns({ byId, policies }), [byId, policies]);
  const groupingOptions = useMemo(() => policyGroupingOptions(byId), [byId]);

  return (
    <>
      <PageHeader title={m.policies()} />
      <DataTable
        label={m.policies()}
        columns={columns}
        rows={policies}
        isLoading={isLoading}
        getRowId={(policy) => policy.id}
        getRowHref={(policy) => routeHref("/policies/$id", { id: policy.id })}
        groupingOptions={groupingOptions}
        onDelete={async (selected) => {
          await deletePolicies(selected);
        }}
        canDelete={(policy) => of(policy).canDelete}
        emptyState={<DataTableEmptyState icon={IconShieldLock} message={m.policiesEmpty()} />}
        {...search}
      />
    </>
  );
}
