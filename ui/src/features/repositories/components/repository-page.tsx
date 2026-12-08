import IconStack2 from "@tabler/icons-react/icons/IconStack2";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { DescriptionSection } from "@/components/description/description-section.tsx";
import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { Tab, TabList, TabPanel, Tabs } from "@/components/ui/tabs";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { DistributionsTab } from "@/features/repositories/components/distributions-tab.tsx";
import { RepositoryProperties } from "@/features/repositories/components/repository-properties.tsx";
import { useDeleteRepositories } from "@/features/repositories/hooks/use-delete-repositories.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { useSaveRepositoryDescription } from "@/features/repositories/hooks/use-save-repository-description.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { repositoryDescriptionSchema } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { RepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import type { ExtraRepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";
import type { Key } from "react";

const route = getRouteApi("/_authenticated/repositories/$id");

// A repository's page, at /repositories/<id>: its name as the title, which can't change, its
// properties in the sidebar and its description below the title, from repositoriesCollection,
// which the route's loader has loaded. The user edits the description in its editor, where the
// actor may update it. A repository that isn't there, since it doesn't exist or the actor can't
// read it, is a page that doesn't exist. A description that the actor can't read leaves its
// section out. Below it, the repository's tabs: the extra tabs that the route passes in, such as
// its packages, then its distributions, where the actor may read or create them; the selected tab
// is the URL's ?tab=, and without a visible tab there's no tab bar.
// The header's ⋯ menu deletes the repository with everything in it, where the actor
// may (useRepositoryPermissions); without it, there's no menu. The breadcrumb "Repositories" links
// to the list only where the actor may open it.
export function RepositoryPage({
  extraTabs = [],
}: {
  extraTabs?: ReadonlyArray<ExtraRepositoryTab>;
}) {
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
  return (
    <RepositoryDetails
      repository={repository}
      extraTabs={extraTabs}
      onDeletingChange={setDeleting}
    />
  );
}

type RepositoryDetailsProps = {
  repository: RepositoryResponse;
  // The tabs that the route adds before the distributions tab.
  extraTabs: ReadonlyArray<ExtraRepositoryTab>;
  // Gets the repository while its delete runs, and undefined once it failed.
  onDeletingChange: (repository: RepositoryResponse | undefined) => void;
};

// The page of a repository that's there: its header, title, description, tabs and sidebar.
function RepositoryDetails({ repository, extraTabs, onDeletingChange }: RepositoryDetailsProps) {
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
          <DescriptionSection
            description={repository.description}
            schema={repositoryDescriptionSchema}
            canEdit={canEdit.description}
            onSave={save}
          />
        )}
        <RepositoryTabs
          repositoryId={repository.id}
          permissions={repositoryPermissions}
          extraTabs={extraTabs}
        />
      </DetailLayout>
    </>
  );
}

type RepositoryTabsProps = {
  repositoryId: string;
  // What the signed-in identity may do to the repository, which decides the visible tabs.
  permissions: RepositoryPermissions;
  // The tabs that the route adds before the distributions tab.
  extraTabs: ReadonlyArray<ExtraRepositoryTab>;
};

// The tabs of a repository's page: the extra tabs, then the distributions, where the actor may read
// or create them. The URL's ?tab= selects one that's visible; a missing or hidden one selects the
// first visible tab. Without a visible tab, it renders nothing.
function RepositoryTabs({ repositoryId, permissions, extraTabs }: RepositoryTabsProps) {
  const { tab } = route.useSearch();
  const navigate = route.useNavigate();
  const visibleTabs = [
    ...extraTabs,
    {
      id: "distributions",
      label: m.repositoryDistributions(),
      icon: IconStack2,
      isVisible: permissions.canViewDistributions,
      panel: <DistributionsTab repositoryId={repositoryId} permissions={permissions} />,
    },
  ].filter((candidate) => candidate.isVisible);
  const selected = visibleTabs.find((candidate) => candidate.id === tab) ?? visibleTabs.at(0);

  if (selected === undefined) {
    return undefined;
  }
  const select = (key: Key) => {
    // The id of a visible tab, which the route's schema lists: its ?tab= takes it as it is.
    const next = visibleTabs.find((candidate) => candidate.id === key)?.id as typeof tab;
    void navigate({ search: (previous) => ({ ...previous, tab: next }), replace: true });
  };
  return (
    <Tabs selectedKey={selected.id} onSelectionChange={select}>
      <TabList aria-label={m.repositoryTabs()}>
        {visibleTabs.map((candidate) => (
          <Tab key={candidate.id} id={candidate.id} icon={candidate.icon}>
            {candidate.label}
          </Tab>
        ))}
      </TabList>
      {visibleTabs.map((candidate) => (
        <TabPanel key={candidate.id} id={candidate.id}>
          {candidate.panel}
        </TabPanel>
      ))}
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
