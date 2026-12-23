import IconSend from "@tabler/icons-react/icons/IconSend";
import { useLiveQuery } from "@tanstack/react-db";
import { useState } from "react";

import { PublishPackagesDialog } from "@/features/packages/components/publish-packages-dialog.tsx";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableBulkAction } from "@/components/ui/data-table";
import type { ReactNode } from "react";

type PublishActionOptions = {
  repositoryId: string;
  // The packages that the list shows.
  packages: ReadonlyArray<PackageResponse>;
  // Whether the user may publish the package into some distribution
  // (usePackagePermissions().of(pkg).canPublish).
  canPublish: (pkg: PackageResponse) => boolean;
  // Whether the user may read the repository's distributions, which the dialog offers.
  canReadDistributions: boolean;
  // The distribution whose packages the list shows, which they're promoted from; the dialog doesn't
  // offer it.
  source?: string;
};

type PublishAction = {
  // For the DataTable: "Publish to…", or "Promote to…" with a source; empty where the user may
  // publish none of the packages, or there's no distribution to publish into, so that it alone
  // doesn't make the rows selectable.
  bulkActions: Array<DataTableBulkAction<PackageResponse>>;
  // The dialog that the action opens, which the list renders next to the DataTable.
  dialog: ReactNode;
};

// The action of a list of packages that publishes the selected ones, as far as canPublish allows,
// into a distribution that the user chooses in a dialog, from repositoryDistributionsCollection,
// which the route's loader has loaded. The API decides it per distribution, so the dialog may still
// answer that it's denied.
export function usePublishAction({
  repositoryId,
  packages,
  canPublish,
  canReadDistributions,
  source,
}: PublishActionOptions): PublishAction {
  const { data: distributions = [] } = useLiveQuery((q) =>
    canReadDistributions
      ? q.from({ distribution: repositoryDistributionsCollection(repositoryId) })
      : undefined,
  );
  // The packages that the dialog publishes, which it keeps while it closes.
  const [publishing, setPublishing] = useState<Array<PackageResponse>>([]);
  const [isOpen, setOpen] = useState(false);
  const targets = distributions.map(distributionKey).filter((name) => name !== source);
  const isOffered = targets.length > 0 && packages.some(canPublish);

  return {
    bulkActions: isOffered
      ? [
          {
            label: source === undefined ? m.packagesPublishTo : m.packagesPromoteTo,
            icon: IconSend,
            appliesTo: canPublish,
            onAction: (selected) => {
              setPublishing(selected);
              setOpen(true);
            },
          },
        ]
      : [],
    dialog: (
      <PublishPackagesDialog
        repositoryId={repositoryId}
        packages={publishing}
        distributions={targets}
        source={source}
        isOpen={isOpen}
        onOpenChange={setOpen}
      />
    ),
  };
}
