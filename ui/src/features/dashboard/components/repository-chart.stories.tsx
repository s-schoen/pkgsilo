import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { RepositoryChart } from "@/features/dashboard/components/repository-chart.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const names = ["internal", "el9", "bookworm"];

const repositories: Array<RepositoryResponse> = names.map((name, index) => ({
  id: `00000000-0000-4000-8000-00000000040${index + 1}`,
  name,
}));
const [internal, el9, bookworm] = repositories;

// internal has the most packages, el9 the largest ones.
const overview: Array<PackageOverviewResponseRepositoriesItem> = [
  { repositoryId: bookworm.id, packages: 41, size: 90_000_000, unpublished: 0 },
  { repositoryId: internal.id, packages: 1820, size: 400_000_000, unpublished: 0 },
  { repositoryId: el9.id, packages: 96, size: 2_100_000_000, unpublished: 0 },
];

// Twelve repositories, so that two are in the rest, with 1 and 2 packages.
const many = Array.from({ length: 12 }, (_, index) => ({
  id: `00000000-0000-4000-8000-0000000005${String(index + 1).padStart(2, "0")}`,
  name: `team-${index + 1}`,
}));

type Canvas = { getAllByRole: (role: string) => Array<HTMLElement> };

// The rows of the chart's table without its head: each bar's name and value, in their order.
function bars(canvas: Canvas) {
  return canvas
    .getAllByRole("row")
    .slice(1)
    .map((row) => [...row.children].map(({ textContent }) => textContent));
}

const meta = preview.meta({
  component: RepositoryChart,
  args: { overview, repositories, onOpen: fn() },
});

// The number of packages first; the switch shows the sizes, which reorders the bars.
export const CountAndSize = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("region", { name: m.dashboardByRepository() })).toBeVisible();
    await expect(canvas.getByRole("radio", { name: m.dashboardCount() })).toBeChecked();
    await expect(bars(canvas)).toEqual([
      ["internal", "1,820"],
      ["el9", "96"],
      ["bookworm", "41"],
    ]);

    await userEvent.click(canvas.getByRole("radio", { name: m.packageSize() }));
    await expect(bars(canvas)).toEqual([
      ["el9", "2.1 GB"],
      ["internal", "400 MB"],
      ["bookworm", "90 MB"],
    ]);

    await userEvent.click(canvas.getByRole("radio", { name: m.dashboardCount() }));
    await expect(bars(canvas)[0]).toEqual(["internal", "1,820"]);
  },
});

// A click on a bar opens its repository.
export const OpenByPointer = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const chart = canvas.getByRole("img", { name: m.dashboardByRepository() });
    const bar = chart.querySelector('path[fill^="var(--color"], rect[fill^="var(--color"]');
    if (!bar) {
      throw new Error("The chart has no bar");
    }
    const { left, top, width, height } = bar.getBoundingClientRect();
    await userEvent.pointer({
      keys: "[MouseLeft]",
      target: bar,
      coords: { clientX: left + width / 2, clientY: top + height / 2 },
    });
    await expect(args.onOpen).toHaveBeenCalledOnce();
    await expect(args.onOpen).toHaveBeenCalledWith(internal.id);
  },
});

// The 10 largest and one bar for the rest. The keyboard opens each repository, but not the rest.
export const Other = meta.story({
  args: {
    repositories: many,
    overview: many.map(({ id }, index) => ({ repositoryId: id, packages: index + 1 })),
  },
  play: async ({ args, canvas, userEvent }) => {
    await expect(bars(canvas)).toHaveLength(11);
    await expect(bars(canvas).at(-1)).toEqual([m.dashboardOther(), "3"]);

    await userEvent.tab();
    await expect(canvas.getByRole("img", { name: m.dashboardByRepository() })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(args.onOpen).toHaveBeenLastCalledWith(many[11].id);

    await userEvent.keyboard("{ArrowDown>10/}{Enter}");
    await expect(canvas.getByRole("status").getAttribute("aria-label")).toContain(
      m.dashboardOther(),
    );
    await expect(args.onOpen).toHaveBeenCalledOnce();
  },
});

// The actor may read no package's size, so there's no switch.
export const HiddenSize = meta.story({
  args: { overview: overview.map(({ repositoryId, packages }) => ({ repositoryId, packages })) },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole("radiogroup")).not.toBeInTheDocument();
    await expect(bars(canvas)).toHaveLength(3);
  },
});

// A repository whose name the actor may not read shows its id.
export const HiddenName = meta.story({
  args: { repositories: [{ id: internal.id }, el9, bookworm] },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("rowheader", { name: internal.id })).toBeInTheDocument();
  },
});

export const NoPackages = meta.story({
  args: {
    overview: repositories.map(({ id }) => ({ repositoryId: id, packages: 0, size: 0 })),
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.packagesEmpty())).toBeVisible();
    await expect(canvas.queryByRole("radiogroup")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
});

// The texts and numbers in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("heading", { name: m.dashboardByRepository({}, { locale: "de" }) }),
    ).toBeVisible();
    await expect(bars(canvas)[0]).toEqual(["internal", "1.820"]);
  },
});
