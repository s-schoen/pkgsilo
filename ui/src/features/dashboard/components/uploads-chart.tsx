import { useId, useMemo, useState } from "react";

import { BarChart } from "@/components/ui/chart";
import { ToggleButton, ToggleButtonGroup } from "@/components/ui/toggle-button";
import { uploadsByDay, uploadsByMonth, utcDay } from "@/features/dashboard/utils/upload-ranges.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { PackageOverviewResponseUploadsItem } from "@/api/gen/client/model/packageOverviewResponseUploadsItem.ts";
import type { BarChartItem } from "@/components/ui/chart";

import styles from "@/features/dashboard/components/uploads-chart.module.css";

type UploadsRange = "days" | "months";

function formatCount(value: number): string {
  return new Intl.NumberFormat(getLocale()).format(value);
}

// The bars of a range, none if it has no uploads.
function barsOf(
  range: UploadsRange,
  uploads: ReadonlyArray<PackageOverviewResponseUploadsItem>,
  today: string,
): Array<BarChartItem> {
  const counts = range === "days" ? uploadsByDay(uploads, today) : uploadsByMonth(uploads, today);
  if (counts.every(({ packages }) => packages === 0)) {
    return [];
  }
  const format = new Intl.DateTimeFormat(getLocale(), {
    timeZone: "UTC",
    month: "short",
    ...(range === "days" ? { day: "numeric" } : { year: "numeric" }),
  });
  return counts.map(({ start, packages }) => ({
    id: utcDay(start),
    label: format.format(start),
    value: packages,
  }));
}

type UploadsChartProps = {
  // The number of uploads per UTC day, as the package overview lists them.
  uploads: ReadonlyArray<PackageOverviewResponseUploadsItem>;
  // The time of these numbers, whose UTC day is the last one of the chart.
  now: Date;
};

// The dashboard's uploads of packages that still exist: a bar for each of the last 30 days, or for
// each of the last 12 months, with a switch between the two. Days and months are in UTC.
export function UploadsChart({ uploads, now }: UploadsChartProps) {
  const headingId = useId();
  const [range, setRange] = useState<UploadsRange>("days");
  // The day, not the time, so that the bars stay the same between renders.
  const today = utcDay(now);
  const items = useMemo(() => barsOf(range, uploads, today), [range, uploads, today]);

  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <div className={styles.header}>
        <h2 id={headingId} className={styles.heading}>
          {m.dashboardUploads()}
        </h2>
        <ToggleButtonGroup
          aria-label={m.dashboardPeriod()}
          selectionMode="single"
          disallowEmptySelection
          selectedKeys={[range]}
          onSelectionChange={(keys) => {
            setRange(keys.has("months") ? "months" : "days");
          }}
        >
          <ToggleButton id="days">{m.dashboardLast30Days()}</ToggleButton>
          <ToggleButton id="months">{m.dashboardLast12Months()}</ToggleButton>
        </ToggleButtonGroup>
      </div>
      <div className={styles.chart}>
        <BarChart
          label={m.dashboardUploads()}
          items={items}
          orientation="vertical"
          categoryLabel={range === "days" ? m.dashboardDay() : m.dashboardMonth()}
          valueLabel={m.packages()}
          formatValue={formatCount}
          emptyText={m.dashboardUploadsEmpty()}
        />
        <p className={styles.hint}>{m.dashboardUploadsHint()}</p>
      </div>
    </section>
  );
}
