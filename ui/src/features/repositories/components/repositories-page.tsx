import IconPackages from "@tabler/icons-react/icons/IconPackages";
import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useMemo } from "react";

import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState, useDataTableSearch } from "@/components/ui/data-table";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  REPOSITORY_FILTERS,
  repositoryColumns,
  repositoryGroupingOptions,
} from "@/features/repositories/components/repository-columns.tsx";
import { useDeleteRepositories } from "@/features/repositories/hooks/use-delete-repositories.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { DataTableDeleteText, DataTableSearchDefaults } from "@/components/ui/data-table";

const route = getRouteApi("/_authenticated/repositories/");

// Ordered by name, until the user picks another order.
const defaults: DataTableSearchDefaults = { sorting: [{ id: "name", desc: false }] };

// Delete's words, whose confirmation says that a repository goes with everything in it.
const deleteText: DataTableDeleteText = {
  label: m.repositoryDelete,
  title: (count) => m.repositoriesDeleteTitle({ count }),
  description: m.repositoriesDeleteDescription,
  icon: IconTrash,
};

// The list of repositories, at /repositories: every repository the actor may read, which the
// route's loader has loaded into repositoriesCollection, with their creators from
// identitiesCollection. Its search, filter, order and grouping live in the URL. The user creates a
// repository and deletes the selected ones, as far as the actor may (useRepositoryPermissions). A
// row links to its repository's page.
export function RepositoriesPage() {
  const { data: repositories, isLoading } = useLiveQuery((q) =>
    q.from({ repository: repositoriesCollection }),
  );
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const search = useDataTableSearch(route, { filters: REPOSITORY_FILTERS, defaults });
  const navigate = useNavigate();
  const deleteRepositories = useDeleteRepositories();
  const { canCreate, of } = useRepositoryPermissions();
  const newRepository = () => {
    void navigate({ to: "/repositories/new" });
  };

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => repositoryColumns({ byId, repositories }), [byId, repositories]);
  const groupingOptions = useMemo(() => repositoryGroupingOptions(byId), [byId]);

  return (
    <>
      <PageHeader
        title={m.repositories()}
        actions={[
          {
            id: "new",
            element: (
              <Button icon={IconPlus} onPress={newRepository}>
                {m.repositoryNew()}
              </Button>
            ),
            isVisible: canCreate,
          },
        ]}
      />
      <DataTable
        label={m.repositories()}
        columns={columns}
        rows={repositories}
        isLoading={isLoading}
        getRowId={(repository) => repository.id}
        getRowHref={(repository) => routeHref("/repositories/$id", { id: repository.id })}
        groupingOptions={groupingOptions}
        onDelete={async (selected) => {
          await deleteRepositories(selected);
        }}
        canDelete={(repository) => of(repository).canDelete}
        deleteText={deleteText}
        emptyState={
          <DataTableEmptyState icon={IconPackages} message={m.repositoriesEmpty()}>
            {canCreate && (
              <Button variant="secondary" onPress={newRepository}>
                {m.repositoryNew()}
              </Button>
            )}
          </DataTableEmptyState>
        }
        {...search}
      />
    </>
  );
}
