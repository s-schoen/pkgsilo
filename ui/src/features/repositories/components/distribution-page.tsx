import IconFileText from "@tabler/icons-react/icons/IconFileText";
import IconPlugConnected from "@tabler/icons-react/icons/IconPlugConnected";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import IconVersions from "@tabler/icons-react/icons/IconVersions";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { Tab, TabList, TabPanel, Tabs } from "@/components/ui/tabs";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  isMissingDistribution,
  removeRepositoryDistribution,
  repositoryDistributionQueryOptions,
} from "@/features/repositories/api/repository-distribution-query.ts";
import { distributionKey } from "@/features/repositories/api/repository-distributions-collection.ts";
import { ChangeMaxVersionsDialog } from "@/features/repositories/components/change-max-versions-dialog.tsx";
import { DistributionIndex } from "@/features/repositories/components/distribution-index.tsx";
import { DistributionProperties } from "@/features/repositories/components/distribution-properties.tsx";
import { DistributionUse } from "@/features/repositories/components/distribution-use.tsx";
import { useDeleteDistributions } from "@/features/repositories/hooks/use-delete-distributions.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { ExtraRepositoryTab } from "@/features/repositories/utils/repository-tabs.ts";
import type { Key } from "react";

const route = getRouteApi("/_authenticated/repositories/$id_/distributions/$name");

type DistributionPageProps = {
  // The tabs that a feature adds before the page's own, as the packages feature adds the
  // distribution's packages: the route passes them in, so this feature never imports that one.
  extraTabs?: ReadonlyArray<ExtraRepositoryTab>;
};

// A distribution's page, at /repositories/<id>/distributions/<name>: its name as the title, which
// can't change, and its properties in the sidebar, from the API's distribution
// (repositoryDistributionQueryOptions) and repositoriesCollection, which the route's loader has
// loaded; below the title, its tabs: the extra tabs, then its current index and how to use it
// with package clients, where the actor may pull the repository. A distribution or a repository that isn't there, since it
// doesn't exist or the actor can't read it, is a page that doesn't exist. The breadcrumbs lead to
// the repositories, where the actor may list them, and to the repository's page. The header's ⋯
// menu changes how many versions the distribution keeps and deletes it, each where the repository
// allows it.
export function DistributionPage({ extraTabs = [] }: DistributionPageProps) {
  const { id, name } = route.useParams();
  const { data: repository } = useLiveQuery((q) =>
    q
      .from({ repository: repositoriesCollection })
      .where(({ repository: row }) => eq(row.id, id))
      .findOne(),
  );
  const {
    data: response,
    error,
    isPending,
  } = useQuery(repositoryDistributionQueryOptions(id, name));

  if (repository === undefined || isMissingDistribution(error)) {
    return <NotFound />;
  }
  if (response === undefined) {
    // The distribution loads again, as after a failed prefetch, or failed otherwise: the page
    // waits, then says that it isn't there.
    return isPending ? null : <NotFound />;
  }
  return (
    <DistributionDetails
      repository={repository}
      distribution={response.data.data}
      extraTabs={extraTabs}
    />
  );
}

type DistributionDetailsProps = {
  repository: RepositoryResponse;
  distribution: DistributionResponse;
  extraTabs: ReadonlyArray<ExtraRepositoryTab>;
};

// The page of a distribution that's there: its header, title, tabs and sidebar.
function DistributionDetails({ repository, distribution, extraTabs }: DistributionDetailsProps) {
  const repositoryPermissions = useRepositoryPermissions();
  const { canUpdateDistribution, canDeleteDistribution, canPull } =
    repositoryPermissions.of(repository);
  const name = distributionKey(distribution);

  return (
    <>
      <PageHeader
        breadcrumbs={[
          {
            label: m.repositories(),
            href: repositoryPermissions.canList ? "/repositories" : undefined,
          },
          {
            label: repositoryName(repository),
            href: routeHref("/repositories/$id", { id: repository.id }),
          },
          { label: name },
        ]}
        actions={[
          {
            id: "menu",
            element: (
              <DistributionActions
                repositoryId={repository.id}
                distribution={distribution}
                canUpdate={canUpdateDistribution}
                canDelete={canDeleteDistribution}
              />
            ),
            isVisible: canUpdateDistribution || canDeleteDistribution,
          },
        ]}
      />
      <DetailLayout
        title={<h1>{name}</h1>}
        sidebar={<DistributionProperties distribution={distribution} />}
      >
        <DistributionTabs
          tabs={[
            ...extraTabs,
            {
              id: "index",
              label: m.distributionIndex(),
              icon: IconFileText,
              isVisible: true,
              panel: <DistributionIndex repositoryId={repository.id} distribution={name} />,
            },
            {
              id: "use",
              label: m.distributionUse(),
              icon: IconPlugConnected,
              // The snippets need the repository's name and format, which the actor may read.
              isVisible:
                canPull && repository.name !== undefined && repository.format !== undefined,
              panel: repository.name !== undefined && repository.format !== undefined && (
                <DistributionUse
                  repositoryId={repository.id}
                  repositoryName={repository.name}
                  format={repository.format}
                  distribution={name}
                  signingKeyId={repository.signingKeyId}
                />
              ),
            },
          ]}
        />
      </DetailLayout>
    </>
  );
}

// The tabs of a distribution's page, those that are visible: the URL's ?tab= selects one; a
// missing or hidden one selects the first visible tab.
function DistributionTabs({ tabs }: { tabs: ReadonlyArray<ExtraRepositoryTab> }) {
  const { tab } = route.useSearch();
  const navigate = route.useNavigate();
  const visibleTabs = tabs.filter((candidate) => candidate.isVisible);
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
      <TabList aria-label={m.distributionTabs()}>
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

type DistributionActionsProps = {
  repositoryId: string;
  distribution: DistributionResponse;
  // What the actor may do to the repository's distributions, which shows each action.
  canUpdate: boolean;
  canDelete: boolean;
};

// The dialog of the ⋯ menu that's open, if any.
type OpenDialog = "maxVersions" | "delete" | undefined;

// The ⋯ menu of a distribution's page, with the change of how many versions it keeps, which opens a
// dialog, and with Delete, which asks first and says that its packages
// stay in the repository's pool. Once the API has deleted the distribution, the page goes to the
// repository's Distributions tab; if the delete fails, which a toast reports, the dialog and the
// page stay.
function DistributionActions({
  repositoryId,
  distribution,
  canUpdate,
  canDelete,
}: DistributionActionsProps) {
  const [openDialog, setOpenDialog] = useState<OpenDialog>();
  const onOpenChange = (dialog: Exclude<OpenDialog, undefined>) => (isOpen: boolean) => {
    setOpenDialog(isOpen ? dialog : undefined);
  };
  const deleteDistributions = useDeleteDistributions(repositoryId);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const name = distributionKey(distribution);

  const confirmDelete = async () => {
    const { deleted } = await deleteDistributions([distribution]);
    if (deleted === 0) {
      throw new Error("the distribution wasn't deleted");
    }
    await navigate({
      to: "/repositories/$id",
      params: { id: repositoryId },
      search: { tab: "distributions" },
    });
    removeRepositoryDistribution(queryClient, repositoryId, name);
  };

  return (
    <>
      <ActionMenu
        aria-label={m.repositoryDistributionActions()}
        items={[
          {
            id: "maxVersions",
            label: m.repositoryDistributionChangeMaxVersions(),
            icon: IconVersions,
            isVisible: canUpdate,
            onAction: () => {
              setOpenDialog("maxVersions");
            },
          },
          {
            id: "delete",
            label: m.repositoryDistributionDelete(),
            icon: IconTrash,
            variant: "danger",
            isVisible: canDelete,
            onAction: () => {
              setOpenDialog("delete");
            },
          },
        ]}
      />
      <ChangeMaxVersionsDialog
        repositoryId={repositoryId}
        name={name}
        maxVersions={distribution.maxVersions ?? 0}
        isOpen={openDialog === "maxVersions"}
        onOpenChange={onOpenChange("maxVersions")}
      />
      <ConfirmDialog
        isOpen={openDialog === "delete"}
        onOpenChange={onOpenChange("delete")}
        title={m.repositoryDistributionDeleteTitle({ name })}
        description={m.repositoryDistributionDeleteDescription()}
        confirmLabel={m.repositoryDistributionDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
