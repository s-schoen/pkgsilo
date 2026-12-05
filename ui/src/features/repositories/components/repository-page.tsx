import IconStack2 from "@tabler/icons-react/icons/IconStack2";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { Tab, TabList, TabPanel, Tabs } from "@/components/ui/tabs";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { DistributionsTab } from "@/features/repositories/components/distributions-tab.tsx";
import { RepositoryDescription } from "@/features/repositories/components/repository-description.tsx";
import { RepositoryProperties } from "@/features/repositories/components/repository-properties.tsx";
import { useDeleteRepositories } from "@/features/repositories/hooks/use-delete-repositories.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { useSaveRepositoryDescription } from "@/features/repositories/hooks/use-save-repository-description.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { repositoryTabs } from "@/features/repositories/utils/repository-tabs.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { RepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import type { RepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";
import type { Key } from "react";

const route = getRouteApi("/_authenticated/repositories/$id");

// A repository's page, at /repositories/<id>: its name as the title, which can't change, its
// properties in the sidebar and its description below the title, from repositoriesCollection,
// which the route's loader has loaded. The user edits the description in its editor, where the
// actor may update it. A repository that isn't there, since it doesn't exist or the actor can't
// read it, is a page that doesn't exist. A description that the actor can't read leaves its
// section out. Below it, the repository's tabs: its distributions, where the actor may read or
// create them; the selected tab is the URL's ?tab=, and without a visible tab there's no tab bar.
// The header's ⋯ menu deletes the repository with everything in it, where the actor
// may (useRepositoryPermissions); without it, there's no menu. The breadcrumb "Repositories" links
// to the list only where the actor may open it.
export function RepositoryPage() {
  const { id } = route.useParams();
  const { data: live } = useLiveQuery((q) =>
    q
      .from({ repository: repositoriesCollection })
      .where(({ repository: row }) => eq(row.id, id))
      .findOne(),
  );
  // The repository that's being deleted: the collection drops it at once, but the page shows it
  // until the API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<RepositoryResponse>();
  const repository = live ?? deleting;

  if (repository === undefined) {
    return <NotFound />;
  }
  return <RepositoryDetails repository={repository} onDeletingChange={setDeleting} />;
}

type RepositoryDetailsProps = {
  repository: RepositoryResponse;
  // Gets the repository while its delete runs, and undefined once it failed.
  onDeletingChange: (repository: RepositoryResponse | undefined) => void;
};

// The page of a repository that's there: its header, title, description, tabs and sidebar.
function RepositoryDetails({ repository, onDeletingChange }: RepositoryDetailsProps) {
  const save = useSaveRepositoryDescription(repository.id);
  const permissions = useRepositoryPermissions();
  const repositoryPermissions = permissions.of(repository);
  const { canDelete, canEdit } = repositoryPermissions;
  const name = repositoryName(repository);

  return (
    <>
      <PageHeader
        breadcrumbs={[
          { label: m.repositories(), href: permissions.canList ? "/repositories" : undefined },
          { label: name },
        ]}
        actions={[
          {
            id: "menu",
            element: (
              <RepositoryActions repository={repository} onDeletingChange={onDeletingChange} />
            ),
            isVisible: canDelete,
          },
        ]}
      />
      <DetailLayout
        title={<h1>{name}</h1>}
        sidebar={<RepositoryProperties repository={repository} />}
      >
        {repository.description !== undefined && (
          <RepositoryDescription
            description={repository.description}
            canEdit={canEdit.description}
            onSave={save}
          />
        )}
        <RepositoryTabs repositoryId={repository.id} permissions={repositoryPermissions} />
      </DetailLayout>
    </>
  );
}

type RepositoryTabsProps = {
  repositoryId: string;
  // What the signed-in identity may do to the repository, which decides the visible tabs.
  permissions: RepositoryPermissions;
};

// The tabs of a repository's page, which the URL's ?tab= selects; a missing or hidden one selects
// the first visible tab. Without a visible tab, it renders nothing.
function RepositoryTabs({ repositoryId, permissions }: RepositoryTabsProps) {
  const { tab } = route.useSearch();
  const navigate = route.useNavigate();
  const visibleTabs: Array<RepositoryTab> = permissions.canViewDistributions
    ? ["distributions"]
    : [];
  const selected = tab !== undefined && visibleTabs.includes(tab) ? tab : visibleTabs.at(0);

  if (selected === undefined) {
    return undefined;
  }
  const select = (key: Key) => {
    const next = repositoryTabs.find((id) => id === key);
    void navigate({ search: (previous) => ({ ...previous, tab: next }), replace: true });
  };
  return (
    <Tabs selectedKey={selected} onSelectionChange={select}>
      <TabList aria-label={m.repositoryTabs()}>
        <Tab id="distributions" icon={IconStack2}>
          {m.repositoryDistributions()}
        </Tab>
      </TabList>
      <TabPanel id="distributions">
        <DistributionsTab repositoryId={repositoryId} permissions={permissions} />
      </TabPanel>
    </Tabs>
  );
}

type RepositoryActionsProps = {
  repository: RepositoryResponse;
  // Gets the repository while its delete runs, and undefined once it failed.
  onDeletingChange: (repository: RepositoryResponse | undefined) => void;
};

// The ⋯ menu of a repository's page, with Delete, which asks first and says that everything in the
// repository goes with it. Once the API has deleted the repository, the page goes to the list; if
// the delete fails, which a toast reports, the dialog and the page stay.
function RepositoryActions({ repository, onDeletingChange }: RepositoryActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const deleteRepositories = useDeleteRepositories();
  const navigate = useNavigate();

  const confirmDelete = async () => {
    onDeletingChange(repository);
    const { deleted } = await deleteRepositories([repository]);
    if (deleted === 0) {
      onDeletingChange(undefined);
      throw new Error("the repository wasn't deleted");
    }
    await navigate({ to: "/repositories" });
  };

  return (
    <>
      <ActionMenu
        aria-label={m.repositoryActions()}
        items={[
          {
            id: "delete",
            label: m.repositoryDelete(),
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
        title={m.repositoryDeleteTitle({ name: repositoryName(repository) })}
        description={m.repositoryDeleteDescription()}
        confirmLabel={m.repositoryDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
