import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";
import { useLiveQuery } from "@tanstack/react-db";
import { useMemo } from "react";

import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { identityGroupsCollection } from "@/features/groups/api/identity-groups-collection.ts";
import { identityGroupColumns } from "@/features/groups/components/identity-group-columns.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import styles from "@/features/groups/components/identity-groups-tab.module.css";

type IdentityGroupsTabProps = {
  // The identity whose groups the tab shows.
  identityId: string;
};

// The Groups tab of an identity's page: the groups that the identity is a member of, which the
// route's loader has loaded into identityGroupsCollection where the actor may read them. It's
// read-only: no search, filters, grouping, display options or delete. Each row links to its group.
// Adding and removing members happens on the group's page, not here.
export function IdentityGroupsTab({ identityId }: IdentityGroupsTabProps) {
  const { data: groups, isLoading } = useLiveQuery((q) =>
    q.from({ group: identityGroupsCollection(identityId) }),
  );
  // The identities that the creators' chips name.
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => identityGroupColumns({ byId }), [byId]);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.groups()}
        columns={columns}
        rows={groups}
        isLoading={isLoading}
        getRowId={(group) => group.id}
        getRowHref={(group) => routeHref("/groups/$id", { id: group.id })}
        hasDisplayOptions={false}
        emptyState={<DataTableEmptyState icon={IconUsersGroup} message={m.identityGroupsEmpty()} />}
      />
    </div>
  );
}
