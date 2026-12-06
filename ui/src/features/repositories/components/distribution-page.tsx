import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  isMissingDistribution,
  removeRepositoryDistribution,
  repositoryDistributionQueryOptions,
} from "@/features/repositories/api/repository-distribution-query.ts";
import { distributionKey } from "@/features/repositories/api/repository-distributions-collection.ts";
import { DistributionProperties } from "@/features/repositories/components/distribution-properties.tsx";
import { useDeleteDistributions } from "@/features/repositories/hooks/use-delete-distributions.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { ReactNode } from "react";

const route = getRouteApi("/_authenticated/repositories/$id_/distributions/$name");

type DistributionPageProps = {
  // What the page shows below its title, such as the distribution's packages, which the packages
  // feature provides: the route passes it in, so this feature never imports that one.
  children?: ReactNode;
};

// A distribution's page, at /repositories/<id>/distributions/<name>: its name as the title, which
// can't change, and its properties in the sidebar, from the API's distribution
// (repositoryDistributionQueryOptions) and repositoriesCollection, which the route's loader has
// loaded; below the title, the children. A distribution or a repository that isn't there, since it
// doesn't exist or the actor can't read it, is a page that doesn't exist. The breadcrumbs lead to
// the repositories, where the actor may list them, and to the repository's page. The header's ⋯
// menu deletes the distribution, where the repository allows it.
export function DistributionPage({ children }: DistributionPageProps) {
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
    <DistributionDetails repository={repository} distribution={response.data.data}>
      {children}
    </DistributionDetails>
  );
}

type DistributionDetailsProps = {
  repository: RepositoryResponse;
  distribution: DistributionResponse;
  children?: ReactNode;
};

// The page of a distribution that's there: its header, title, the children and the sidebar.
function DistributionDetails({ repository, distribution, children }: DistributionDetailsProps) {
  const repositoryPermissions = useRepositoryPermissions();
  const { canDeleteDistribution } = repositoryPermissions.of(repository);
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
              <DistributionActions repositoryId={repository.id} distribution={distribution} />
            ),
            isVisible: canDeleteDistribution,
          },
        ]}
      />
      <DetailLayout
        title={<h1>{name}</h1>}
        sidebar={<DistributionProperties distribution={distribution} />}
      >
        {children}
      </DetailLayout>
    </>
  );
}

type DistributionActionsProps = {
  repositoryId: string;
  distribution: DistributionResponse;
};

// The ⋯ menu of a distribution's page, with Delete, which asks first and says that its packages
// stay in the repository's pool. Once the API has deleted the distribution, the page goes to the
// repository's Distributions tab; if the delete fails, which a toast reports, the dialog and the
// page stay.
function DistributionActions({ repositoryId, distribution }: DistributionActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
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
            id: "delete",
            label: m.repositoryDistributionDelete(),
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
        title={m.repositoryDistributionDeleteTitle({ name })}
        description={m.repositoryDistributionDeleteDescription()}
        confirmLabel={m.repositoryDistributionDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
