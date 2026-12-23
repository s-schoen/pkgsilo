import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconSend from "@tabler/icons-react/icons/IconSend";
import IconSendOff from "@tabler/icons-react/icons/IconSendOff";
import IconStack2 from "@tabler/icons-react/icons/IconStack2";
import { useLiveQuery } from "@tanstack/react-db";
import { useMemo, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { Menu, MenuItem, MenuTrigger } from "@/components/ui/menu";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { creatorChip, creatorPreview } from "@/features/identities/components/identity-columns.tsx";
import {
  usePublishPackage,
  useUnpublishPackage,
} from "@/features/packages/hooks/use-package-distributions.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableColumnDef, DataTableDeleteText } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

import styles from "@/features/packages/components/package-distributions.module.css";

// A distribution that the package is published in, a row of the list, with who published it there
// and when, unless pkgsilo doesn't know or the actor may not read it.
type Publication = { name: string; createdBy?: string; createdAt?: string };

// The rows of a package: its distributions, in the API's order, with what publications says of
// each. The API leaves publications out when the actor may not read it, and holds nulls for a
// package published before pkgsilo recorded who did it.
function publicationsOf({
  distributions,
  publications = [],
}: PackageDistributionsProps["pkg"]): Array<Publication> {
  const byName = new Map(publications.map((row) => [row.distribution, row]));
  return distributions.map((name) => ({
    name,
    createdBy: byName.get(name)?.createdBy ?? undefined,
    createdAt: byName.get(name)?.createdAt ?? undefined,
  }));
}

// The list's columns: a distribution icon, the distribution's name as the title, and chips for who
// published the package into it and when, which a row without them lacks. byId resolves who did.
function publicationColumns(byId: IdentitiesById): Array<DataTableColumnDef<Publication>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconStack2 aria-hidden />,
    },
    {
      id: "name",
      accessorKey: "name",
      meta: { label: m.packageDistributionName, placement: "title" },
      enableSorting: false,
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: { label: m.packagePublishedBy, placement: "property" },
      // The value is an id, which the search makes no sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.packagePublishedAt, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) =>
        row.original.createdAt !== undefined && (
          <Badge variant="property" icon={IconCalendarPlus}>
            {formatRelativeTime(new Date(row.original.createdAt), getLocale())}
          </Badge>
        ),
      // The chip can't hold RelativeTime's tooltip, since it's a control itself: its card shows
      // the date and the time instead.
      preview: {
        content: ({ createdAt }) =>
          createdAt !== undefined && (
            <time dateTime={createdAt}>{formatDateTime(new Date(createdAt), getLocale())}</time>
          ),
      },
    },
  ];
}

// The words of the list's delete, which unpublishes: the package stays in the pool and in the
// other distributions.
const unpublishText: DataTableDeleteText = {
  label: m.packageUnpublish,
  title: (count) => m.packageUnpublishTitle({ count }),
  description: m.packageUnpublishDescription,
  icon: IconSendOff,
};

type PackageDistributionsProps = {
  repositoryId: string;
  // The package, whose distributions the actor may read.
  pkg: PackageResponse & { distributions: Array<string> };
  // Whether the user may publish the package into some distribution
  // (usePackagePermissions().of(pkg).canPublish).
  canPublish: boolean;
  // Whether the user may unpublish it from some distribution it's in (….canUnpublish).
  canUnpublish: boolean;
  // Whether the user may read the repository's distributions, which Publish offers
  // (useRepositoryPermissions().of(repository).canReadDistributions).
  canReadDistributions: boolean;
};

// The distributions that a package's page lists: those it's published in, with who published it there
// and when, and a search, which the user unpublishes it from, one or the selected ones, after a confirmation, where canUnpublish
// allows it. Publish, in the toolbar and the empty state, opens a menu of the repository's other
// distributions, which publishes it into the chosen one, where canPublish allows it and the actor
// may read the distributions. The API decides both per distribution, so a denied one answers 403,
// which a toast reports.
export function PackageDistributions({
  repositoryId,
  pkg,
  canPublish,
  canUnpublish,
  canReadDistributions,
}: PackageDistributionsProps) {
  const unpublish = useUnpublishPackage(repositoryId, pkg);
  // The identities that name who published it, which the route's loader has loaded.
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const columns = useMemo(
    () => publicationColumns(new Map(identities.map((identity) => [identity.id, identity]))),
    [identities],
  );
  const rows = publicationsOf(pkg);
  const publishMenu = (variant: "primary" | "secondary") =>
    canPublish &&
    canReadDistributions && <PublishMenu repositoryId={repositoryId} pkg={pkg} variant={variant} />;

  return (
    <div className={styles.list}>
      <DataTable
        label={m.packageDistributions()}
        columns={columns}
        rows={rows}
        getRowId={(publication) => publication.name}
        hasDisplayOptions={false}
        onDelete={
          canUnpublish
            ? async (selected) => {
                await unpublish(selected.map((publication) => publication.name));
              }
            : undefined
        }
        deleteText={unpublishText}
        toolbarActions={rows.length > 0 && publishMenu("primary")}
        emptyState={
          <DataTableEmptyState icon={IconStack2} message={m.packageDistributionsEmpty()}>
            {publishMenu("secondary")}
          </DataTableEmptyState>
        }
      />
    </div>
  );
}

type PublishMenuProps = {
  repositoryId: string;
  pkg: PackageResponse & { distributions: Array<string> };
  // The button's variant: primary in the toolbar, secondary in the empty state.
  variant: "primary" | "secondary";
};

// The Publish button and its menu of the repository's distributions that the package isn't in yet,
// from repositoryDistributionsCollection, which the route's loader has loaded; choosing one
// publishes the package into it while the button is pending. Without another distribution, it
// renders nothing.
function PublishMenu({ repositoryId, pkg, variant }: PublishMenuProps) {
  const { data: distributions } = useLiveQuery((q) =>
    q.from({ distribution: repositoryDistributionsCollection(repositoryId) }),
  );
  const publish = usePublishPackage(repositoryId, pkg);
  const [isPublishing, setPublishing] = useState(false);
  const candidates = distributions
    .map(distributionKey)
    .filter((name) => !pkg.distributions.includes(name));

  if (candidates.length === 0) {
    return null;
  }
  const choose = async (name: string) => {
    setPublishing(true);
    try {
      await publish(name);
    } finally {
      setPublishing(false);
    }
  };
  return (
    <MenuTrigger>
      <Button variant={variant} icon={IconSend} isPending={isPublishing}>
        {m.packagePublish()}
      </Button>
      <Menu
        placement="bottom end"
        aria-label={m.packagePublishInto()}
        onAction={(key) => void choose(String(key))}
      >
        {candidates.map((name) => (
          <MenuItem key={name} id={name} icon={IconStack2}>
            {name}
          </MenuItem>
        ))}
      </Menu>
    </MenuTrigger>
  );
}
