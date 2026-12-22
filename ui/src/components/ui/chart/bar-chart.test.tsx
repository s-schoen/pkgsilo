import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { BarChart } from "@/components/ui/chart";
import { truncate } from "@/components/ui/chart/bar-chart-definition.ts";

import type { BarChartItem } from "@/components/ui/chart";

const items: Array<BarChartItem> = [
  { id: "1", label: "internal", value: 1200 },
  { id: "2", label: "el9", value: 0 },
  { id: "other", label: "Other", value: 30, isNeutral: true },
];

const texts = {
  label: "Packages by repository",
  categoryLabel: "Repository",
  valueLabel: "Packages",
  emptyText: "No packages",
};

describe.each(["horizontal", "vertical"] as const)("a %s BarChart", (orientation) => {
  // The library sets the chart's markup through innerHTML, where the UI's Content-Security-Policy
  // blocks style attributes. This fails when an upgrade writes another one than chart-renderer.ts
  // removes.
  it("writes no style attribute in the chart's markup", () => {
    render(<BarChart {...texts} items={items} orientation={orientation} />);

    const chart = screen.getByRole("img", { name: texts.label });
    expect(chart.outerHTML).toContain("<path");
    expect(chart.outerHTML).not.toMatch(/\sstyle=/);
  });

  it("holds the formatted values in a table", () => {
    render(
      <BarChart
        {...texts}
        items={items}
        orientation={orientation}
        formatValue={(value) => `${value} kB`}
      />,
    );

    const rows = within(screen.getByRole("table", { name: texts.label })).getAllByRole("row");
    expect(rows.map((row) => row.textContent)).toEqual([
      "RepositoryPackages",
      "internal1200 kB",
      "el90 kB",
      "Other30 kB",
    ]);
  });
});

describe("truncate", () => {
  it.each([
    ["internal", 8, "internal"],
    ["internal", 7, "intern…"],
    ["🙂🙂🙂", 3, "🙂🙂🙂"],
    ["🙂🙂🙂", 2, "🙂…"],
  ])("cuts %s to %d characters", (value, max, expected) => {
    expect(truncate(value, max)).toBe(expected);
  });
});
