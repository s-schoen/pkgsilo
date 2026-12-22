import { useId, useMemo, useState } from "react";

import { BarChart } from "@/components/ui/chart";
import { ToggleButton, ToggleButtonGroup } from "@/components/ui/toggle-button";
import { rankRepositories } from "@/features/dashboard/utils/repository-ranking.ts";
import { packageTotals } from "@/features/dashboard/utils/totals.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { formatFileSize } from "@/utils/file-size.ts";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { BarChartItem } from "@/components/ui/chart";
import type { RepositoryMeasure } from "@/features/dashboard/utils/repository-ranking.ts";

import styles from "@/features/dashboard/components/repository-chart.module.css";

// The id of the bar for the rest, which no repository has: theirs are UUIDs.
const otherId = "other";

function formatCount(value: number): string {
  return new Intl.NumberFormat(getLocale()).format(value);
}

function formatSize(value: number): string {
  return formatFileSize(value, getLocale());
}

type RepositoryChartProps = {
  // The package numbers per repository, as the package overview lists them.
  overview: ReadonlyArray<PackageOverviewResponseRepositoriesItem>;
  // The repositories that the actor may read, which name the bars.
  repositories: ReadonlyArray<RepositoryResponse>;
  // Called with the id of the repository whose bar the user chooses.
  onOpen: (id: string) => void;
};

// The dashboard's largest repositories, by their number of packages or the size of their files, with
// one bar for the rest. The switch between the two hides if the actor may read no package's size, or
// if there are no packages.
export function RepositoryChart({ overview, repositories, onOpen }: RepositoryChartProps) {
  const headingId = useId();
  const [selected, setSelected] = useState<RepositoryMeasure>("packages");
  const totals = packageTotals(overview);
  const hasSwitch = totals.packages > 0 && totals.size !== undefined;
  // A refetch may hide the sizes while they show.
  const measure = hasSwitch ? selected : "packages";

  const items = useMemo(() => {
    const { largest, other } = rankRepositories(overview, repositories, measure);
    const bars: Array<BarChartItem> = largest.map(({ id, name, value }) => ({
      id,
      label: name,
      value,
    }));
    if (other !== undefined) {
      bars.push({ id: otherId, label: m.dashboardOther(), value: other, isNeutral: true });
    }
    return bars;
  }, [overview, repositories, measure]);

  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <div className={styles.header}>
        <h2 id={headingId} className={styles.heading}>
          {m.dashboardByRepository()}
        </h2>
        {hasSwitch && (
          <ToggleButtonGroup
            aria-label={m.dashboardMeasure()}
            selectionMode="single"
            disallowEmptySelection
            selectedKeys={[measure]}
            onSelectionChange={(keys) => {
              setSelected(keys.has("size") ? "size" : "packages");
            }}
          >
            <ToggleButton id="packages">{m.dashboardCount()}</ToggleButton>
            <ToggleButton id="size">{m.packageSize()}</ToggleButton>
          </ToggleButtonGroup>
        )}
      </div>
      <div className={styles.chart}>
        <BarChart
          label={m.dashboardByRepository()}
          items={items}
          categoryLabel={m.dashboardRepository()}
          valueLabel={measure === "size" ? m.packageSize() : m.packages()}
          formatValue={measure === "size" ? formatSize : formatCount}
          emptyText={m.packagesEmpty()}
          onSelect={onOpen}
        />
      </div>
    </section>
  );
}
