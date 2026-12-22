import { useLiveQuery } from "@tanstack/react-db";
import { useId } from "react";

import { Badge } from "@/components/ui/badge";
import { Link } from "@/components/ui/link";
import { RelativeTime } from "@/components/ui/relative-time";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import { useRoutePreload } from "@/hooks/use-route-preload.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { PackageOverviewResponseLatestItem } from "@/api/gen/client/model/packageOverviewResponseLatestItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

import styles from "@/features/dashboard/components/latest-uploads.module.css";

type LatestUploadsProps = {
  // The newest packages that the actor may read, newest first, as the package overview lists them.
  packages: ReadonlyArray<PackageOverviewResponseLatestItem>;
  // The repositories that the actor may read, which name each package's repository.
  repositories: ReadonlyArray<RepositoryResponse>;
};

// The dashboard's latest uploads: each package's name and version, a link to its page, with its
// architecture, its repository, who uploaded it and how long ago. A field that the actor can't read
// is left out, and so is who uploaded it while the identities are missing, as when they failed to
// load: IdentityReference would call everyone unknown. Without the name and the version, the link
// shows the package's id. Without packages, the section hides.
export function LatestUploads({ packages, repositories }: LatestUploadsProps) {
  const headingId = useId();
  const { isReady: hasIdentities } = useLiveQuery((q) =>
    q.from({ identity: identitiesCollection }),
  );

  if (packages.length === 0) {
    return null;
  }
  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <h2 id={headingId} className={styles.heading}>
        {m.dashboardLatestUploads()}
      </h2>
      <ul className={styles.list}>
        {packages.map((pkg) => (
          <Upload
            key={pkg.id}
            pkg={pkg}
            repositoryName={repositories.find(({ id }) => id === pkg.repositoryId)?.name}
            hasIdentities={hasIdentities}
          />
        ))}
      </ul>
    </section>
  );
}

type UploadProps = {
  pkg: PackageOverviewResponseLatestItem;
  // The name of the package's repository, undefined if the actor can't read it.
  repositoryName: string | undefined;
  // Whether the identities have loaded, which name who uploaded the package.
  hasIdentities: boolean;
};

// A package's row, whose link preloads the package's page on the user's intent.
function Upload({ pkg, repositoryName, hasIdentities }: UploadProps) {
  const href = routeHref("/repositories/$id/packages/$packageId", {
    id: pkg.repositoryId,
    packageId: pkg.id,
  });
  const preloadProps = useRoutePreload(href);

  return (
    <li className={styles.row}>
      <span className={styles.package}>
        <Link href={href} {...preloadProps}>
          {packageLabel(pkg)}
        </Link>
        {pkg.architecture !== undefined && <Badge>{pkg.architecture}</Badge>}
      </span>
      <span className={styles.details}>
        {repositoryName !== undefined && (
          <span className={styles.repository}>{repositoryName}</span>
        )}
        {hasIdentities && pkg.createdBy !== undefined && <IdentityReference id={pkg.createdBy} />}
        <RelativeTime date={pkg.createdAt} />
      </span>
    </li>
  );
}
