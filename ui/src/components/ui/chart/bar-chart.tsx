import { Chart } from "@tanstack/charts/react/core";
import { useMemo, useState } from "react";
import { Group } from "react-aria-components/Group";
import { VisuallyHidden } from "react-aria-components/VisuallyHidden";

import { barChartDefinition } from "@/components/ui/chart/bar-chart-definition.ts";
import { chartRenderer } from "@/components/ui/chart/chart-renderer.ts";

import type {
  BarChartItem,
  BarChartOrientation,
} from "@/components/ui/chart/bar-chart-definition.ts";

import styles from "@/components/ui/chart/bar-chart.module.css";

// The height of vertical bars with their axis, and of the row of one horizontal bar, in px.
const verticalHeight = 240;
const rowHeight = 32;

type BarChartProps = {
  // The chart's name, for a screen reader: a message.
  label: string;
  // The bars, in the order they show. Keep the array between renders (useMemo): a new one draws the
  // chart again.
  items: ReadonlyArray<BarChartItem>;
  // horizontal for a ranking, whose names may be long; vertical for days or months.
  orientation?: BarChartOrientation;
  // What the bars are, such as "Repository", and what their length is, such as "Packages": messages
  // that head the columns of the table; the tooltip names the value with the second.
  categoryLabel: string;
  valueLabel: string;
  // Formats a value for the user, by default as it is. Define it outside of the component, or keep it
  // between renders.
  formatValue?: (value: number) => string;
  // What shows instead of the chart when there are no items: a message.
  emptyText: string;
  // Called with the id of the bar that the user chooses, with a click or with Enter or Space on the
  // bar that the arrow keys reached. A neutral bar can't be chosen.
  onSelect?: (id: string) => void;
};

// A bar chart: <BarChart label={m.packagesByRepository()} items={[{ id, label: "internal", value: 12 }]}
// categoryLabel={m.repository()} valueLabel={m.packages()} emptyText={m.noPackages()} />.
// Each bar shows its value in a tooltip, on hover and as the arrow keys move through the bars, and a
// screen reader gets all the values as a table. The only component that uses TanStack Charts.
export function BarChart({
  label,
  items,
  orientation = "horizontal",
  categoryLabel,
  valueLabel,
  formatValue = String,
  emptyText,
  onSelect,
}: BarChartProps) {
  const [isOverChoice, setIsOverChoice] = useState(false);
  const definition = useMemo(
    () => barChartDefinition(orientation, { items, valueLabel, formatValue }),
    [items, orientation, valueLabel, formatValue],
  );

  if (items.length === 0) {
    return <p className={styles.empty}>{emptyText}</p>;
  }
  return (
    // Tells the keyboard's focus of the chart from the pointer's, which the library doesn't.
    <Group
      role="presentation"
      className={styles.chart}
      data-selectable={(onSelect !== undefined && isOverChoice) || undefined}
    >
      <Chart
        definition={definition}
        renderer={chartRenderer}
        ariaLabel={label}
        height={orientation === "horizontal" ? items.length * rowHeight : verticalHeight}
        onFocusChange={(point) => {
          setIsOverChoice(point !== null && !point.datum.isNeutral);
        }}
        onSelect={(point) => {
          if (point && !point.datum.isNeutral) {
            onSelect?.(point.datum.id);
          }
        }}
      />
      <VisuallyHidden>
        <table>
          <caption>{label}</caption>
          <thead>
            <tr>
              <th scope="col">{categoryLabel}</th>
              <th scope="col">{valueLabel}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id}>
                <th scope="row">{item.label}</th>
                <td>{formatValue(item.value)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </VisuallyHidden>
    </Group>
  );
}
