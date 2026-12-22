import { barX, barY, defineChart, text } from "@tanstack/charts";
import { decorative } from "@tanstack/charts/mark/decorative";
import { scaleBand } from "@tanstack/charts/scales/band";
import { scaleLinear } from "@tanstack/charts/scales/linear";
import { tooltip } from "@tanstack/charts/tooltip";

import type { ChartPoint, DomChartDefinition } from "@tanstack/charts";

// A bar of a chart.
export type BarChartItem = {
  // Identifies the bar, and is what onSelect gets. Unique within the chart.
  id: string;
  // The bar's name on the axis, in the tooltip and in the table, such as a repository's name or a day.
  label: string;
  // The bar's length: a whole number of 0 or more, such as a count or a size in bytes.
  value: number;
  // A bar that stands for no single thing, as "Other": it's grey and can't be chosen.
  isNeutral?: boolean;
};

export type BarChartOrientation = "horizontal" | "vertical";

type BarChartOptions = {
  items: ReadonlyArray<BarChartItem>;
  valueLabel: string;
  formatValue: (value: number) => string;
};

// The sizes of the chart's parts in px, as the library takes them.
const barThickness = 20;
const barRadius = 4;
const labelFontSize = 12;
const labelGap = 6;
// A generous width of a character of a label, which limits how many fit.
const characterWidth = 7;

// The names beside horizontal bars take at most this share of the chart's width.
const labelShare = 0.35;

// How many steps the value axis of vertical bars has at most.
const maxTicks = 4;

function barColor({ isNeutral }: BarChartItem): string {
  return isNeutral ? "var(--color-text-placeholder)" : "var(--color-accent)";
}

function focusedBarColor({ isNeutral }: BarChartItem): string {
  return isNeutral ? "var(--color-text-tertiary)" : "var(--color-accent-hovered)";
}

// The text, cut with an ellipsis if it's longer than max characters.
export function truncate(value: string, max: number): string {
  const characters = Array.from(value);
  return characters.length <= max ? value : `${characters.slice(0, max - 1).join("")}…`;
}

// A name's row or column on the category axis: the bars' ids, since two bars may share a label.
function categoryScale(items: ReadonlyArray<BarChartItem>) {
  return scaleBand<string>()
    .domain(items.map(({ id }) => id))
    .padding(0.2);
}

// Finds the label of a bar's id.
function labelFinder(items: ReadonlyArray<BarChartItem>) {
  const labels = new Map(items.map(({ id, label }) => [id, label]));
  return (id: string) => labels.get(id) ?? id;
}

// The longest value, and 1 if all are 0, so that the scale has a length.
function maxValue(items: ReadonlyArray<BarChartItem>): number {
  return Math.max(1, ...items.map(({ value }) => value));
}

// How both charts look. The colors are the tokens, which the browser resolves, so a change of the
// color scheme needs no new chart.
const theme = {
  foreground: "var(--color-text-secondary)",
  muted: "var(--color-text-tertiary)",
  grid: "var(--color-border-subtle)",
};

// The names and values at the axes. The library fades them unless they set an opacity, which would
// cost the tokens their contrast.
const tickLabels = { fontSize: labelFontSize, opacity: 1 };

const barOptions = {
  key: "id",
  fill: barColor,
  maxThickness: barThickness,
  radius: { end: barRadius },
  states: [
    {
      when: { focus: "primary" },
      style: { fill: ({ datum }: { datum: BarChartItem }) => focusedBarColor(datum) },
    },
  ],
} as const;

// How both charts behave.
function interaction(
  orientation: BarChartOrientation,
  { valueLabel, formatValue }: BarChartOptions,
) {
  return {
    // The arrow keys move along the bars as they show; by default, they'd go from the shortest
    // horizontal bar to the longest.
    focus: orientation === "horizontal" ? "group-y" : "group-x",
    // The bar changes its color instead.
    focusRing: false,
    tooltip: {
      use: tooltip,
      // A click chooses a bar, so it doesn't pin the tooltip.
      sticky: false,
      content: ([{ datum }]: ReadonlyArray<ChartPoint<BarChartItem>>) => ({
        title: datum.label,
        rows: [
          { label: valueLabel, value: formatValue(datum.value), color: focusedBarColor(datum) },
        ],
      }),
    },
  } as const;
}

// Bars from left to right, with their name before them and their value behind them.
function horizontalDefinition(options: BarChartOptions): BarChartDefinition {
  const { items, formatValue } = options;
  const labelOf = labelFinder(items);
  const valueCharacters = Math.max(...items.map(({ value }) => formatValue(value).length));

  return defineChart(
    ({ width }) => {
      const maxCharacters = Math.max(6, Math.floor((width * labelShare) / characterWidth));
      return {
        marks: [
          barX(items, { ...barOptions, x: "value", y: "id" }),
          decorative(
            text(items, {
              x: "value",
              y: "id",
              text: ({ value }) => formatValue(value),
              anchor: "start",
              dx: labelGap,
              fontSize: labelFontSize,
              fill: "var(--color-text-secondary)",
            }),
          ),
        ],
        scales: {
          x: { scale: scaleLinear().domain([0, maxValue(items)]), axis: false },
          y: {
            scale: categoryScale(items),
            axis: {
              line: false,
              ticks: { size: 0, format: (id: string) => truncate(labelOf(id), maxCharacters) },
              tickLabels: { ...tickLabels, thin: false },
            },
          },
        },
        // The room for the value behind the longest bar.
        margin: { right: labelGap + valueCharacters * characterWidth },
        theme,
      };
    },
    interaction("horizontal", options),
  );
}

// Bars from the bottom up, with a value axis at their start and their names below them.
function verticalDefinition(options: BarChartOptions): BarChartDefinition {
  const { items, formatValue } = options;
  const max = maxValue(items);
  // Whole steps only: half a package doesn't exist.
  const ticks = Math.min(maxTicks, max);

  return defineChart(
    {
      marks: [barY(items, { ...barOptions, x: "id", y: "value" })],
      scales: {
        x: {
          scale: categoryScale(items),
          axis: {
            line: { stroke: "var(--color-border-strong)", strokeOpacity: 1 },
            ticks: { size: 0, format: labelFinder(items) },
            tickLabels: { ...tickLabels, thin: { minGap: 8 } },
          },
        },
        y: {
          scale: scaleLinear().domain([0, max]),
          nice: ticks,
          grid: { strokeOpacity: 1 },
          axis: {
            line: false,
            ticks: { count: ticks, size: 0, format: formatValue },
            tickLabels: { ...tickLabels },
          },
        },
      },
      theme,
    },
    interaction("vertical", options),
  );
}

type BarChartDefinition = DomChartDefinition<BarChartItem>;

// The chart that TanStack Charts draws for the items, of which there's at least one.
export function barChartDefinition(
  orientation: BarChartOrientation,
  options: BarChartOptions,
): BarChartDefinition {
  return orientation === "horizontal" ? horizontalDefinition(options) : verticalDefinition(options);
}
