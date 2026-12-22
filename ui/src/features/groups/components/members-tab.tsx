import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconUserMinus from "@tabler/icons-react/icons/IconUserMinus";
import IconUsers from "@tabler/icons-react/icons/IconUsers";
import { useLiveQuery } from "@tanstack/react-db";
import { useCallback, useMemo, useState } from "react";

import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import {
  groupMembersCollection,
  memberKey,
} from "@/features/groups/api/group-members-collection.ts";
import { AddMemberDialog } from "@/features/groups/components/add-member-dialog.tsx";
import {
  memberColumns,
  memberName,
  memberSorting,
} from "@/features/groups/components/member-columns.tsx";
import { useRemoveGroupMembers } from "@/features/groups/hooks/use-remove-group-members.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";
import type { DataTableDeleteText } from "@/components/ui/data-table";
import type { GroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import type { ReactNode } from "react";

import styles from "@/features/groups/components/members-tab.module.css";

// The words of the list's delete: members leave the group, their identities stay.
const removeText: DataTableDeleteText = {
  label: m.groupMemberRemove,
  title: (count) => m.groupMembersRemoveTitle({ count }),
  description: m.groupMembersRemoveDescription,
  icon: IconUserMinus,
};

type MembersTabProps = {
  // The group whose members the tab shows.
  groupId: string;
  // What the signed-in identity may do to the group (useGroupPermissions().of).
  permissions: Pick<GroupPermissions, "canReadMembers" | "canAddMember" | "canRemoveMember">;
};

// The Members tab of a group's page: the group's members, in the order they were added, which the
// route's loader has loaded into groupMembersCollection where the actor may read them, with the
// search but without filters, grouping or display options. Each row links to the member's identity.
// The user removes members, one or the selected ones, after a confirmation, where the actor may.
// "Add member", in the toolbar and the empty state where the actor may add members, opens the dialog
// that adds one (AddMemberDialog). An actor that may only add members sees no list, only a state that
// says it can't see them, whose button adds one: the group may have members all the same.
export function MembersTab({ groupId, permissions }: MembersTabProps) {
  const { canReadMembers, canAddMember, canRemoveMember } = permissions;
  const [isAdding, setAdding] = useState(false);
  const openAdd = () => {
    setAdding(true);
  };
  const emptyState = (
    <DataTableEmptyState
      icon={IconUsers}
      message={canReadMembers ? m.groupMembersEmpty() : m.groupMembersHidden()}
    >
      {canAddMember && (
        <Button variant="secondary" onPress={openAdd}>
          {m.groupMemberAdd()}
        </Button>
      )}
    </DataTableEmptyState>
  );
  const addButton = canAddMember && (
    <Button icon={IconPlus} onPress={openAdd}>
      {m.groupMemberAdd()}
    </Button>
  );

  return (
    <>
      {canReadMembers ? (
        <MemberList
          groupId={groupId}
          canRemove={canRemoveMember}
          emptyState={emptyState}
          toolbarActions={addButton}
        />
      ) : (
        emptyState
      )}
      {canAddMember && (
        <AddMemberDialog
          groupId={groupId}
          canReadMembers={canReadMembers}
          isOpen={isAdding}
          onOpenChange={setAdding}
        />
      )}
    </>
  );
}

type MemberListProps = {
  groupId: string;
  // Whether the user may remove members.
  canRemove: boolean;
  // What the list shows without members.
  emptyState: ReactNode;
  // The list's own actions, at the toolbar's end, while it has members.
  toolbarActions: ReactNode;
};

// The list of the group's members, for an actor that may read them.
function MemberList({ groupId, canRemove, emptyState, toolbarActions }: MemberListProps) {
  const live = useLiveQuery((q) => q.from({ member: groupMembersCollection(groupId) }));
  const { data: members, isLoading } = live;
  const loadFailure = loadFailureOf(live);
  // The identities that name the members and who added them.
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const currentId = useGetCurrentSession().data?.data.data.identityId;

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => memberColumns({ byId, currentId }), [byId, currentId]);
  const nameOf = useCallback((member: MemberResponse) => memberName(member, byId), [byId]);
  const removeMembers = useRemoveGroupMembers(groupId, nameOf);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.groupMembers()}
        columns={columns}
        rows={members}
        isLoading={isLoading}
        loadFailure={loadFailure}
        getRowId={memberKey}
        getRowHref={(member) => routeHref("/identities/$id", { id: memberKey(member) })}
        initialSorting={memberSorting}
        hasDisplayOptions={false}
        // Without members, the empty state's button adds one instead.
        toolbarActions={(members.length > 0 || loadFailure) && toolbarActions}
        onDelete={
          canRemove
            ? async (selected) => {
                await removeMembers(selected);
              }
            : undefined
        }
        deleteText={removeText}
        emptyState={emptyState}
      />
    </div>
  );
}
