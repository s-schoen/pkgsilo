import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { BarChart } from "@/components/ui/chart";

import type { BarChartItem } from "@/components/ui/chart";

const repositories: Array<BarChartItem> = [
  { id: "1", label: "internal", value: 182 },
  { id: "2", label: "el9", value: 96 },
  { id: "3", label: "bookworm", value: 41 },
  { id: "4", label: "staging", value: 3 },
  { id: "other", label: "Other", value: 28, isNeutral: true },
];

const uploads: Array<BarChartItem> = Array.from({ length: 30 }, (_, day) => ({
  id: `day-${day + 1}`,
  label: `Nov ${day + 1}`,
  value: (day * 7) % 11,
}));

const longLabels: Array<BarChartItem> = [
  { id: "1", label: "internal-tools-for-the-platform-team-bookworm-backports", value: 1_200_000 },
  { id: "2", label: "third-party-mirrors-with-a-rather-long-name", value: 800_000 },
];

const megabytes = (value: number) => `${value / 1_000_000} MB`;

// The bar of the item at index, a shape filled with a token.
function barOf(chart: HTMLElement, index: number): Element {
  const bar = [
    ...chart.querySelectorAll('path[fill^="var(--color"], rect[fill^="var(--color"]'),
  ].at(index);
  if (!bar) {
    throw new Error(`The chart has no bar ${index}`);
  }
  return bar;
}

// The chart finds the bar under the pointer by its position.
function centerOf(element: Element) {
  const { left, top, width, height } = element.getBoundingClientRect();
  return { clientX: left + width / 2, clientY: top + height / 2 };
}

const meta = preview.meta({
  component: BarChart,
  args: {
    label: "Packages by repository",
    items: repositories,
    categoryLabel: "Repository",
    valueLabel: "Packages",
    emptyText: "No packages",
  },
});

// A ranking, with a neutral bar for the rest. Hovering a bar shows its value.
export const Horizontal = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const chart = canvas.getByRole("img", { name: args.label });
    const bar = barOf(chart, 0);
    await userEvent.pointer({ target: bar, coords: centerOf(bar) });
    await expect(canvas.getByRole("status")).toHaveAccessibleName(/internal\s+Packages: 182/);
    await expect(canvas.getByRole("table", { name: args.label })).toBeInTheDocument();
  },
});

// A bar for each day, whose labels thin out where they'd overlap.
export const Vertical = meta.story({
  args: {
    label: "Uploads",
    items: uploads,
    orientation: "vertical",
    categoryLabel: "Day",
  },
  play: async ({ args, canvas, userEvent }) => {
    const chart = canvas.getByRole("img", { name: args.label });
    const bar = barOf(chart, 1);
    await userEvent.pointer({ target: bar, coords: centerOf(bar) });
    await expect(canvas.getByRole("status")).toHaveAccessibleName(/Nov \d+\s+Packages: \d+/);
  },
});

// A click chooses a bar, but not the neutral one.
export const SelectByPointer = meta.story({
  args: { onSelect: fn() },
  play: async ({ args, canvas, userEvent }) => {
    const chart = canvas.getByRole("img", { name: args.label });
    const neutral = barOf(chart, 4);
    await userEvent.pointer({ keys: "[MouseLeft]", target: neutral, coords: centerOf(neutral) });
    await expect(args.onSelect).not.toHaveBeenCalled();

    const bar = barOf(chart, 1);
    await userEvent.pointer({ keys: "[MouseLeft]", target: bar, coords: centerOf(bar) });
    await expect(args.onSelect).toHaveBeenCalledOnce();
    await expect(args.onSelect).toHaveBeenCalledWith("2");
  },
});

// The arrow keys move through the bars, and Enter chooses one, but not the neutral one.
export const SelectByKeyboard = meta.story({
  args: { onSelect: fn() },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("img", { name: args.label })).toHaveFocus();

    // The focus starts on the first bar, and each arrow key moves on to the next one below.
    for (const [index, { id, label, isNeutral }] of repositories.entries()) {
      if (index > 0) {
        await userEvent.keyboard("{ArrowDown}");
      }
      await expect(canvas.getByRole("status").getAttribute("aria-label")).toContain(label);
      await userEvent.keyboard("{Enter}");
      if (isNeutral) {
        await expect(args.onSelect).not.toHaveBeenCalledWith(id);
      } else {
        await expect(args.onSelect).toHaveBeenLastCalledWith(id);
      }
    }
    await expect(args.onSelect).toHaveBeenCalledTimes(4);
  },
});

// The value axis has whole steps only.
export const SmallValues = meta.story({
  args: {
    label: "Uploads",
    items: uploads.slice(0, 7).map((item, index) => ({ ...item, value: index % 3 })),
    orientation: "vertical",
    categoryLabel: "Day",
  },
  play: async ({ canvas }) => {
    await expect(canvas.queryByText("0.5")).not.toBeInTheDocument();
  },
});

export const OneBar = meta.story({ args: { items: repositories.slice(0, 1) } });

// Every value is 0, so no bar shows, but its name and value do.
export const Zeros = meta.story({
  args: { items: repositories.map((item) => ({ ...item, value: 0 })) },
});

export const Empty = meta.story({
  args: { items: [] },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByText(args.emptyText)).toBeVisible();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
});

// A long name is cut on the axis, and whole in the tooltip and the table.
export const LongLabels = meta.story({
  args: { items: longLabels, formatValue: megabytes },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("rowheader", { name: longLabels[0]?.label })).toBeInTheDocument();
  },
});

// On a narrow screen, the chart stays within its column.
export const Narrow = meta.story({
  args: { items: longLabels, formatValue: megabytes },
  render: (args) => (
    <div data-testid="column" style={{ inlineSize: "16rem" }}>
      <BarChart {...args} />
    </div>
  ),
  play: async ({ args, canvas }) => {
    const column = canvas.getByTestId("column").getBoundingClientRect();
    const chart = canvas.getByRole("img", { name: args.label });
    await waitFor(async () => {
      for (const label of chart.querySelectorAll("text")) {
        const { left, right } = label.getBoundingClientRect();
        await expect(left).toBeGreaterThanOrEqual(column.left - 1);
        await expect(right).toBeLessThanOrEqual(column.right + 1);
      }
    });
  },
});

export const NarrowVertical = meta.story({
  args: {
    label: "Uploads",
    items: uploads,
    orientation: "vertical",
    categoryLabel: "Day",
  },
  render: (args) => (
    <div style={{ inlineSize: "16rem" }}>
      <BarChart {...args} />
    </div>
  ),
});
