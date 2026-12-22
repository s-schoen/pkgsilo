import { expect, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { UploadsChart } from "@/features/dashboard/components/uploads-chart.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageOverviewResponseUploadsItem } from "@/api/gen/client/model/packageOverviewResponseUploadsItem.ts";

// Shortly after midnight UTC, so the last day has only begun.
const now = new Date("2026-12-22T00:10:00Z");

const uploads: Array<PackageOverviewResponseUploadsItem> = [
  { date: "2026-01-31", packages: 1200 },
  { date: "2026-06-15", packages: 310 },
  { date: "2026-11-02", packages: 95 },
  { date: "2026-11-23", packages: 4 },
  { date: "2026-12-01", packages: 12 },
  { date: "2026-12-09", packages: 7 },
  { date: "2026-12-21", packages: 18 },
  { date: "2026-12-22", packages: 3 },
];

type Canvas = { getAllByRole: (role: string) => Array<HTMLElement> };

// The rows of the chart's table without its head: each bar's date and value, in their order.
function bars(canvas: Canvas) {
  return canvas
    .getAllByRole("row")
    .slice(1)
    .map((row) => [...row.children].map(({ textContent }) => textContent));
}

const meta = preview.meta({
  component: UploadsChart,
  args: { uploads, now },
});

// The last 30 days first; the switch shows the last 12 months.
export const DaysAndMonths = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("region", { name: m.dashboardUploads() })).toBeVisible();
    await expect(canvas.getByText(m.dashboardUploadsHint())).toBeVisible();
    await expect(canvas.getByRole("radio", { name: m.dashboardLast30Days() })).toBeChecked();
    await expect(bars(canvas)).toHaveLength(30);
    await expect(bars(canvas)[0]).toEqual(["Nov 23", "4"]);
    await expect(bars(canvas)[1]).toEqual(["Nov 24", "0"]);
    await expect(bars(canvas).at(-1)).toEqual(["Dec 22", "3"]);

    await userEvent.click(canvas.getByRole("radio", { name: m.dashboardLast12Months() }));
    await expect(bars(canvas)).toHaveLength(12);
    await expect(bars(canvas)[0]).toEqual(["Jan 2026", "1,200"]);
    await expect(bars(canvas)[1]).toEqual(["Feb 2026", "0"]);
    await expect(bars(canvas).at(-1)).toEqual(["Dec 2026", "40"]);

    await userEvent.click(canvas.getByRole("radio", { name: m.dashboardLast30Days() }));
    await expect(bars(canvas)).toHaveLength(30);
  },
});

// The uploads are older than 30 days, so only the months have bars.
export const NoneInThe30Days = meta.story({
  args: { uploads: uploads.slice(0, 3) },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByText(m.dashboardUploadsEmpty())).toBeVisible();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();

    await userEvent.click(canvas.getByRole("radio", { name: m.dashboardLast12Months() }));
    await expect(canvas.queryByText(m.dashboardUploadsEmpty())).not.toBeInTheDocument();
    await expect(bars(canvas)).toHaveLength(12);
  },
});

export const NoUploads = meta.story({
  args: { uploads: [] },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.dashboardUploadsEmpty())).toBeVisible();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
});

// On a narrow screen, the dates thin out, so that none overlaps the next one, in either range.
export const Narrow = meta.story({
  globals: { locale: "de" },
  render: (args) => (
    <div style={{ inlineSize: "18rem" }}>
      <UploadsChart {...args} />
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    const expectNoOverlap = async (pattern: RegExp) => {
      await waitFor(async () => {
        const chart = canvas.getByRole("img", { name: m.dashboardUploads({}, { locale: "de" }) });
        const dates = [...chart.querySelectorAll("text")]
          .filter(({ textContent }) => pattern.test(textContent))
          .map((label) => label.getBoundingClientRect())
          .toSorted((a, b) => a.left - b.left);
        await expect(dates.length).toBeGreaterThan(1);
        for (const [index, { left }] of dates.slice(1).entries()) {
          await expect(left).toBeGreaterThan(dates[index].right);
        }
      });
    };

    await expectNoOverlap(/^\d+\. \p{L}+/u);
    await userEvent.click(
      canvas.getByRole("radio", { name: m.dashboardLast12Months({}, { locale: "de" }) }),
    );
    await expectNoOverlap(/ 2026$/);
  },
});

// The texts, dates and numbers in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByText(m.dashboardUploadsHint({}, { locale: "de" }))).toBeVisible();
    await expect(bars(canvas).at(-1)).toEqual(["22. Dez.", "3"]);

    await userEvent.click(
      canvas.getByRole("radio", { name: m.dashboardLast12Months({}, { locale: "de" }) }),
    );
    await expect(bars(canvas)[0]).toEqual(["Jan. 2026", "1.200"]);
  },
});
