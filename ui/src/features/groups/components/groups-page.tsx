import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";
import { useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useMemo } from "react";

import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState, useDataTableSearch } from "@/components/ui/data-table";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import {
  GROUP_FILTERS,
  groupColumns,
  groupGroupingOptions,
} from "@/features/groups/components/group-columns.tsx";
import { useDeleteGroups } from "@/features/groups/hooks/use-delete-groups.ts";
import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DataTableSearchDefaults } from "@/components/ui/data-table";

const route = getRouteApi("/_authenticated/groups/");

// Ordered by name, until the user picks another order.
const defaults: DataTableSearchDefaults = { sorting: [{ id: "name", desc: false }] };

// The list of groups, at /groups: every group the actor may read, which the route's loader has
// loaded into groupsCollection, with their creators from identitiesCollection. Its search, filter,
// order and grouping live in the URL. The user creates a group and deletes the selected ones, as
// far as the actor may (useGroupPermissions).
export function GroupsPage() {
  const { data: groups, isLoading } = useLiveQuery((q) => q.from({ group: groupsCollection }));
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const search = useDataTableSearch(route, { filters: GROUP_FILTERS, defaults });
  const navigate = useNavigate();
  const deleteGroups = useDeleteGroups();
  const { canCreate, of } = useGroupPermissions();
  const newGroup = () => {
    void navigate({ to: "/groups/new" });
  };

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => groupColumns({ byId, groups }), [byId, groups]);
  const groupingOptions = useMemo(() => groupGroupingOptions(byId), [byId]);

  return (
    <>
      <PageHeader
        title={m.groups()}
        actions={[
          {
            id: "new",
            element: (
              <Button icon={IconPlus} onPress={newGroup}>
                {m.groupNew()}
              </Button>
            ),
            isVisible: canCreate,
          },
        ]}
      />
      <DataTable
        label={m.groups()}
        columns={columns}
        rows={groups}
        isLoading={isLoading}
        getRowId={(group) => group.id}
        getRowHref={(group) => routeHref("/groups/$id", { id: group.id })}
        groupingOptions={groupingOptions}
        onDelete={async (selected) => {
          await deleteGroups(selected);
        }}
        canDelete={(group) => of(group).canDelete}
        emptyState={
          <DataTableEmptyState icon={IconUsersGroup} message={m.groupsEmpty()}>
            {canCreate && (
              <Button variant="secondary" onPress={newGroup}>
                {m.groupNew()}
              </Button>
            )}
          </DataTableEmptyState>
        }
        {...search}
      />
    </>
  );
}
