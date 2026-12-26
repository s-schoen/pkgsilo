import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconStack2 from "@tabler/icons-react/icons/IconStack2";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { useLiveQuery } from "@tanstack/react-db";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { CreateDistributionDialog } from "@/features/repositories/components/create-distribution-dialog.tsx";
import {
  distributionColumns,
  distributionSorting,
} from "@/features/repositories/components/distribution-columns.tsx";
import { useDeleteDistributions } from "@/features/repositories/hooks/use-delete-distributions.ts";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DataTableDeleteText } from "@/components/ui/data-table";
import type { RepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import type { ReactNode } from "react";

import styles from "@/features/repositories/components/distributions-tab.module.css";

// The words of the list's delete, whose confirmation says that clients lose the distributions.
const deleteText: DataTableDeleteText = {
  label: m.repositoryDistributionDelete,
  title: (count) => m.repositoryDistributionsDeleteTitle({ count }),
  description: m.repositoryDistributionsDeleteDescription,
  icon: IconTrash,
};

type DistributionsTabProps = {
  // The repository whose distributions the tab shows.
  repositoryId: string;
  // What the signed-in identity may do to the repository (useRepositoryPermissions().of).
  permissions: Pick<
    RepositoryPermissions,
    | "canReadDistributions"
    | "canCreateDistribution"
    | "canUpdateDistribution"
    | "canDeleteDistribution"
  >;
};

// The Distributions tab of a repository's page: the repository's distributions, in the order they
// were created, which the route's loader has loaded into repositoryDistributionsCollection where
// the actor may read them, with the search but without filters, grouping or display options. The
// user deletes distributions, one or the selected ones, after a confirmation, where the actor may.
// "New distribution", in the toolbar and the empty state where the actor may create one, opens the
// dialog that creates one (CreateDistributionDialog). An actor that may only create distributions
// sees no list, only a state that says it can't see them, whose button creates one.
export function DistributionsTab({ repositoryId, permissions }: DistributionsTabProps) {
  const {
    canReadDistributions,
    canCreateDistribution,
    canUpdateDistribution,
    canDeleteDistribution,
  } = permissions;
  const [isCreating, setCreating] = useState(false);
  const openCreate = () => {
    setCreating(true);
  };
  const emptyState = (
    <DataTableEmptyState
      icon={IconStack2}
      message={
        canReadDistributions ? m.repositoryDistributionsEmpty() : m.repositoryDistributionsHidden()
      }
    >
      {canCreateDistribution && (
        <Button variant="secondary" onPress={openCreate}>
          {m.repositoryDistributionNew()}
        </Button>
      )}
    </DataTableEmptyState>
  );
  const createButton = canCreateDistribution && (
    <Button icon={IconPlus} onPress={openCreate}>
      {m.repositoryDistributionNew()}
    </Button>
  );

  return (
    <>
      {canReadDistributions ? (
        <DistributionList
          repositoryId={repositoryId}
          canDelete={canDeleteDistribution}
          emptyState={emptyState}
          toolbarActions={createButton}
        />
      ) : (
        emptyState
      )}
      {canCreateDistribution && (
        <CreateDistributionDialog
          repositoryId={repositoryId}
          canLimitVersions={canUpdateDistribution}
          isOpen={isCreating}
          onOpenChange={setCreating}
        />
      )}
    </>
  );
}

type DistributionListProps = {
  repositoryId: string;
  // Whether the user may delete distributions.
  canDelete: boolean;
  // What the list shows without distributions.
  emptyState: ReactNode;
  // The list's own actions, at the toolbar's end, while it has distributions.
  toolbarActions: ReactNode;
};

// The list of the repository's distributions, for an actor that may read them, whose rows link to
// their pages.
function DistributionList({
  repositoryId,
  canDelete,
  emptyState,
  toolbarActions,
}: DistributionListProps) {
  const live = useLiveQuery((q) =>
    q.from({ distribution: repositoryDistributionsCollection(repositoryId) }),
  );
  const { data: distributions, isLoading } = live;
  const loadFailure = loadFailureOf(live);
  // The identities that name who created the distributions.
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => distributionColumns({ byId }), [byId]);
  const deleteDistributions = useDeleteDistributions(repositoryId);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.repositoryDistributions()}
        columns={columns}
        rows={distributions}
        isLoading={isLoading}
        loadFailure={loadFailure}
        getRowId={distributionKey}
        getRowHref={(distribution) =>
          routeHref("/repositories/$id/distributions/$name", {
            id: repositoryId,
            name: distributionKey(distribution),
          })
        }
        initialSorting={distributionSorting}
        hasDisplayOptions={false}
        // Without distributions, the empty state's button creates one instead.
        toolbarActions={(distributions.length > 0 || loadFailure) && toolbarActions}
        onDelete={
          canDelete
            ? async (selected) => {
                await deleteDistributions(selected);
              }
            : undefined
        }
        deleteText={deleteText}
        emptyState={emptyState}
      />
    </div>
  );
}
