import IconTrash from "@tabler/icons-react/icons/IconTrash";
import IconUsers from "@tabler/icons-react/icons/IconUsers";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { Tab, TabList, TabPanel, Tabs } from "@/components/ui/tabs";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { GroupProperties } from "@/features/groups/components/group-properties.tsx";
import { MembersTab } from "@/features/groups/components/members-tab.tsx";
import { useDeleteGroups } from "@/features/groups/hooks/use-delete-groups.ts";
import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { useSaveGroupField } from "@/features/groups/hooks/use-save-group-field.ts";
import { groupName } from "@/features/groups/utils/group-name.ts";
import { groupNameSchema } from "@/features/groups/utils/group-schema.ts";
import { groupTabs } from "@/features/groups/utils/group-tabs.ts";
import { m } from "@/paraglide/messages.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { GroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import type { GroupTab } from "@/features/groups/utils/group-tabs.ts";
import type { Key } from "react";

const route = getRouteApi("/_authenticated/groups/$id");

// A group's page, at /groups/<id>: its name as the title and its properties in the sidebar, from
// groupsCollection, which the route's loader has loaded. The user edits the name in place, where
// the actor may update it. A group that isn't there, since it doesn't exist or the actor can't read
// it, is a page that doesn't exist. Below the title, the group's tabs: its members, where the actor
// may read or add them; the selected tab is the URL's ?tab=, and without a visible tab there's no
// tab bar. The header's ⋯ menu deletes the group, where the actor may
// (useGroupPermissions); without it, there's no menu. The breadcrumb "Groups" links to the list
// only where the actor may open it.
export function GroupPage() {
  const { id } = route.useParams();
  const { data: live } = useLiveQuery((q) =>
    q
      .from({ group: groupsCollection })
      .where(({ group: row }) => eq(row.id, id))
      .findOne(),
  );
  // The group that's being deleted: the collection drops it at once, but the page shows it until
  // the API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<GroupResponse>();
  const group = live ?? deleting;

  if (group === undefined) {
    return <NotFound />;
  }
  return <GroupDetails group={group} onDeletingChange={setDeleting} />;
}

type GroupDetailsProps = {
  group: GroupResponse;
  // Gets the group while its delete runs, and undefined once it failed.
  onDeletingChange: (group: GroupResponse | undefined) => void;
};

// The page of a group that's there: its header, title and sidebar.
function GroupDetails({ group, onDeletingChange }: GroupDetailsProps) {
  const save = useSaveGroupField(group.id);
  const permissions = useGroupPermissions();
  const groupPermissions = permissions.of(group);
  const { canDelete, canEdit } = groupPermissions;
  const name = groupName(group);

  return (
    <>
      <PageHeader
        breadcrumbs={[
          { label: m.groups(), href: permissions.canList ? "/groups" : undefined },
          { label: name },
        ]}
        actions={[
          {
            id: "menu",
            element: <GroupActions group={group} onDeletingChange={onDeletingChange} />,
            isVisible: canDelete,
          },
        ]}
      />
      <DetailLayout
        title={
          // Without a readable name, the title falls back to the id, which isn't a name to edit.
          group.name === undefined ? (
            <h1>{name}</h1>
          ) : (
            <InlineTextFieldForm
              value={group.name}
              schema={groupNameSchema}
              label={m.groupName()}
              placeholder={m.groupName()}
              variant="title"
              isReadOnly={!canEdit.name}
              onSave={async (value) => save("name", value)}
            />
          )
        }
        sidebar={<GroupProperties group={group} />}
      >
        <GroupTabs groupId={group.id} permissions={groupPermissions} />
      </DetailLayout>
    </>
  );
}

type GroupTabsProps = {
  groupId: string;
  // What the signed-in identity may do to the group, which decides the visible tabs.
  permissions: GroupPermissions;
};

// The tabs of a group's page, which the URL's ?tab= selects; a missing or hidden one selects the
// first visible tab. Without a visible tab, it renders nothing.
function GroupTabs({ groupId, permissions }: GroupTabsProps) {
  const { tab } = route.useSearch();
  const navigate = route.useNavigate();
  const visibleTabs: Array<GroupTab> = permissions.canViewMembers ? ["members"] : [];
  const selected = tab !== undefined && visibleTabs.includes(tab) ? tab : visibleTabs.at(0);

  if (selected === undefined) {
    return undefined;
  }
  const select = (key: Key) => {
    const next = groupTabs.find((id) => id === key);
    void navigate({ search: (previous) => ({ ...previous, tab: next }), replace: true });
  };
  return (
    <Tabs selectedKey={selected} onSelectionChange={select}>
      <TabList aria-label={m.groupTabs()}>
        <Tab id="members" icon={IconUsers}>
          {m.groupMembers()}
        </Tab>
      </TabList>
      <TabPanel id="members">
        <MembersTab groupId={groupId} permissions={permissions} />
      </TabPanel>
    </Tabs>
  );
}

type GroupActionsProps = {
  group: GroupResponse;
  // Gets the group while its delete runs, and undefined once it failed.
  onDeletingChange: (group: GroupResponse | undefined) => void;
};

// The ⋯ menu of a group's page, with Delete, which asks first. Once the API has deleted the group,
// the page goes to the list; if the delete fails, which a toast reports, the dialog and the page
// stay.
function GroupActions({ group, onDeletingChange }: GroupActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const deleteGroups = useDeleteGroups();
  const navigate = useNavigate();

  const confirmDelete = async () => {
    onDeletingChange(group);
    const { deleted } = await deleteGroups([group]);
    if (deleted === 0) {
      onDeletingChange(undefined);
      throw new Error("the group wasn't deleted");
    }
    await navigate({ to: "/groups" });
  };

  return (
    <>
      <ActionMenu
        aria-label={m.groupActions()}
        items={[
          {
            id: "delete",
            label: m.groupDelete(),
            icon: IconTrash,
            variant: "danger",
            onAction: () => {
              setDeleteOpen(true);
            },
          },
        ]}
      />
      <ConfirmDialog
        isOpen={isDeleteOpen}
        onOpenChange={setDeleteOpen}
        title={m.groupDeleteTitle({ name: groupName(group) })}
        description={m.groupDeleteDescription()}
        confirmLabel={m.groupDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
