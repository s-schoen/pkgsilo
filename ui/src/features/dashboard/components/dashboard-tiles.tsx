import { packageTotals, repositoryFormats } from "@/features/dashboard/utils/totals.ts";
import { repositoryFormatInfo } from "@/features/repositories/utils/repository-format.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { formatFileSize } from "@/utils/file-size.ts";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

import styles from "@/features/dashboard/components/dashboard-tiles.module.css";

type DashboardTilesProps = {
  // The repositories that the actor may read.
  repositories: ReadonlyArray<RepositoryResponse>;
  // The package numbers per repository; undefined hides their tiles, as for an actor that may not
  // read packages.
  overview: ReadonlyArray<PackageOverviewResponseRepositoriesItem> | undefined;
};

// The dashboard's numbers: the repositories, split by format, the packages and the size of their
// files. The split leaves out the repositories whose format the actor may not read, and the
// storage hides if it may read no package's size.
export function DashboardTiles({ repositories, overview }: DashboardTilesProps) {
  const locale = getLocale();
  const count = new Intl.NumberFormat(locale);
  const formats = repositoryFormats(repositories)
    .map((entry) => `${count.format(entry.count)} ${repositoryFormatInfo[entry.format].label()}`)
    .join(" · ");
  const totals = overview === undefined ? undefined : packageTotals(overview);

  return (
    <dl className={styles.tiles}>
      <Tile label={m.repositories()} value={count.format(repositories.length)} detail={formats} />
      {totals !== undefined && <Tile label={m.packages()} value={count.format(totals.packages)} />}
      {totals?.size !== undefined && (
        <Tile label={m.dashboardStorage()} value={formatFileSize(totals.size, locale)} />
      )}
    </dl>
  );
}

// A number with its name, and a line that breaks it down, unless that's empty.
function Tile({ label, value, detail = "" }: { label: string; value: string; detail?: string }) {
  return (
    <div className={styles.tile}>
      <dt className={styles.label}>{label}</dt>
      <dd className={styles.value}>{value}</dd>
      {detail !== "" && <dd className={styles.detail}>{detail}</dd>}
    </div>
  );
}
