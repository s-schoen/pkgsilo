import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useId, useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { repositoryPackagesCollection } from "@/features/packages/api/repository-packages-collection.ts";
import { PackageDependencies } from "@/features/packages/components/package-dependencies.tsx";
import { PackageDistributions } from "@/features/packages/components/package-distributions.tsx";
import { PackageProperties } from "@/features/packages/components/package-properties.tsx";
import { useDeletePackages } from "@/features/packages/hooks/use-delete-packages.ts";
import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { repositoryPackagesTabId } from "@/features/packages/hooks/use-repository-packages-tab.tsx";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

import styles from "@/features/packages/components/package-page.module.css";

// The space between the name and the version in the title, which keeps them apart in the heading's
// accessible name too: the version's span alone wouldn't.
const nameVersionSeparator = " ";

const route = getRouteApi("/_authenticated/repositories/$id_/packages/$packageId");

// A package's page, at /repositories/<id>/packages/<packageId>, from repositoriesCollection and
// repositoryPackagesCollection, which the route's loader has loaded: its name and version as the
// title, its summary and description below it, its distributions, its dependencies where the actor
// may read them, and its properties in the sidebar. A package or a repository that isn't there,
// since it doesn't exist or the actor can't read it, is a page that doesn't exist. The breadcrumbs
// lead to the repositories, where the actor may list them, and to the repository's page, which opens
// on its Packages tab.
export function PackagePage() {
  const { id, packageId } = route.useParams();
  const { canRead } = usePackagePermissions();
  const { data: repository } = useLiveQuery((q) =>
    q
      .from({ repository: repositoriesCollection })
      .where(({ repository: row }) => eq(row.id, id))
      .findOne(),
  );
  const { data: live, isLoading } = useLiveQuery((q) =>
    q
      .from({ pkg: repositoryPackagesCollection(id) })
      .where(({ pkg: row }) => eq(row.id, packageId))
      .findOne(),
  );
  // The package that's being deleted: the collection drops it at once, but the page shows it
  // until the API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<PackageResponse>();
  const pkg = live ?? deleting;

  if (!canRead || repository === undefined) {
    return <NotFound />;
  }
  if (pkg === undefined) {
    // The packages load when the actor's permissions list didn't promise any (the route's loader),
    // and the page waits for them before it says that this one isn't there.
    return isLoading ? null : <NotFound />;
  }
  return <PackageDetails repository={repository} pkg={pkg} onDeletingChange={setDeleting} />;
}

type PackageDetailsProps = {
  repository: RepositoryResponse;
  pkg: PackageResponse;
  // Gets the package while its delete runs, and undefined once it failed.
  onDeletingChange: (pkg: PackageResponse | undefined) => void;
};

// The page of a package that's there: its header, title, description, distributions,
// dependencies and sidebar.
function PackageDetails({ repository, pkg, onDeletingChange }: PackageDetailsProps) {
  const repositoryPermissions = useRepositoryPermissions();
  const { canReadDistributions } = repositoryPermissions.of(repository);
  const { canDelete, canReadDependencies, canDownload, canPublish, canUnpublish } =
    usePackagePermissions().of(pkg);
  const descriptionId = useId();
  const distributionsId = useId();
  const dependenciesId = useId();
  const label = packageLabel(pkg);
  const { distributions } = pkg;
  const hasDescription =
    (pkg.summary !== undefined && pkg.summary !== "") ||
    (pkg.description !== undefined && pkg.description !== "");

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
            // The repository's page opens on its first tab, the Packages tab.
            href: routeHref("/repositories/$id", { id: repository.id }),
          },
          { label },
        ]}
        actions={[
          {
            id: "menu",
            element: <PackageActions pkg={pkg} onDeletingChange={onDeletingChange} />,
            isVisible: canDelete,
          },
        ]}
      />
      <DetailLayout
        title={
          <h1 className={styles.title}>
            {pkg.name ?? pkg.id}
            {pkg.version !== undefined && (
              <>
                {nameVersionSeparator}
                <span className={styles.version}>{pkg.version}</span>
              </>
            )}
          </h1>
        }
        sidebar={
          <PackageProperties repositoryId={repository.id} pkg={pkg} canDownload={canDownload} />
        }
      >
        {hasDescription && (
          <section className={styles.section} aria-labelledby={descriptionId}>
            <h2 id={descriptionId} className={styles.heading}>
              {m.packageDescription()}
            </h2>
            {pkg.summary !== undefined && pkg.summary !== "" && (
              <p className={styles.summary}>{pkg.summary}</p>
            )}
            {pkg.description !== undefined && pkg.description !== "" && (
              <p className={styles.description}>{pkg.description}</p>
            )}
          </section>
        )}
        {distributions !== undefined && (
          <section className={styles.section} aria-labelledby={distributionsId}>
            <h2 id={distributionsId} className={styles.heading}>
              {m.packageDistributions()}
            </h2>
            <PackageDistributions
              repositoryId={repository.id}
              pkg={{ ...pkg, distributions }}
              canPublish={canPublish}
              canUnpublish={canUnpublish}
              canReadDistributions={canReadDistributions}
            />
          </section>
        )}
        {canReadDependencies && (
          <section className={styles.section} aria-labelledby={dependenciesId}>
            <h2 id={dependenciesId} className={styles.heading}>
              {m.packageDependencies()}
            </h2>
            <PackageDependencies repositoryId={repository.id} packageId={pkg.id} />
          </section>
        )}
      </DetailLayout>
    </>
  );
}

type PackageActionsProps = {
  pkg: PackageResponse;
  // Gets the package while its delete runs, and undefined once it failed.
  onDeletingChange: (pkg: PackageResponse | undefined) => void;
};

// The ⋯ menu of a package's page, with Delete, which asks first and says that the file goes with
// it and that it leaves every distribution. Once the API has deleted the package, the page goes to
// the repository's Packages tab; if the delete fails, which a toast reports, the dialog and the page
// stay.
function PackageActions({ pkg, onDeletingChange }: PackageActionsProps) {
  const { id } = route.useParams();
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const deletePackages = useDeletePackages(id);
  const navigate = useNavigate();

  const confirmDelete = async () => {
    onDeletingChange(pkg);
    const { deleted } = await deletePackages([pkg]);
    if (deleted === 0) {
      onDeletingChange(undefined);
      throw new Error("the package wasn't deleted");
    }
    await navigate({
      to: "/repositories/$id",
      params: { id },
      search: { tab: repositoryPackagesTabId },
    });
  };

  return (
    <>
      <ActionMenu
        aria-label={m.packageActions()}
        items={[
          {
            id: "delete",
            label: m.packageDelete(),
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
        title={m.packageDeleteTitle({ name: packageLabel(pkg) })}
        description={m.packageDeleteDescription()}
        confirmLabel={m.packageDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
