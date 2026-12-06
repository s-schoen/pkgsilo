import IconSend from "@tabler/icons-react/icons/IconSend";
import IconSendOff from "@tabler/icons-react/icons/IconSendOff";
import IconStack2 from "@tabler/icons-react/icons/IconStack2";
import { useLiveQuery } from "@tanstack/react-db";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { Menu, MenuItem, MenuTrigger } from "@/components/ui/menu";
import {
  usePublishPackage,
  useUnpublishPackage,
} from "@/features/packages/hooks/use-package-distributions.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableColumnDef, DataTableDeleteText } from "@/components/ui/data-table";

import styles from "@/features/packages/components/package-distributions.module.css";

// A distribution that the package is published in, a row of the list.
type Publication = { name: string };

// The list's columns: a distribution icon and the distribution's name as the title, in the order
// the API names them.
const columns: Array<DataTableColumnDef<Publication>> = [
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
];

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

// The distributions that a package's page lists: those it's published in, with a search, which the
// user unpublishes it from, one or the selected ones, after a confirmation, where canUnpublish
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
  const rows = pkg.distributions.map((name) => ({ name }));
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
