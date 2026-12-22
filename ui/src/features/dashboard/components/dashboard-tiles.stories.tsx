import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { DashboardTiles } from "@/features/dashboard/components/dashboard-tiles.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const repositories: Array<RepositoryResponse> = [
  { id: "00000000-0000-4000-8000-000000000401", name: "internal", format: "deb" },
  { id: "00000000-0000-4000-8000-000000000402", name: "el9", format: "rpm" },
  { id: "00000000-0000-4000-8000-000000000403", name: "public", format: "deb" },
];

const overview: Array<PackageOverviewResponseRepositoriesItem> = [
  { repositoryId: repositories[0].id, packages: 1024, size: 2_100_000_000, unpublished: 12 },
  { repositoryId: repositories[1].id, packages: 210, size: 1_000_000_000, unpublished: 0 },
  { repositoryId: repositories[2].id, packages: 0, size: 0, unpublished: 0 },
];

// The tiles' names, in their order.
function labels(canvas: { queryAllByRole: (role: string) => Array<HTMLElement> }) {
  return canvas.queryAllByRole("term").map(({ textContent }) => textContent);
}

const meta = preview.meta({
  component: DashboardTiles,
  args: { repositories, overview },
});

export const AllTiles = meta.story({
  play: async ({ canvas }) => {
    await expect(labels(canvas)).toEqual([m.repositories(), m.packages(), m.dashboardStorage()]);
    await expect(canvas.getByText("2 deb · 1 rpm")).toBeVisible();
    await expect(canvas.getByText("1,234")).toBeVisible();
    await expect(canvas.getByText("3.1 GB")).toBeVisible();
  },
});

// The numbers and the names in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.dashboardStorage({}, { locale: "de" }))).toBeVisible();
    await expect(canvas.getByText("1.234")).toBeVisible();
    await expect(canvas.getByText("3,1 GB")).toBeVisible();
  },
});

// The actor may read the size of no package, and the format of no repository.
export const HiddenFields = meta.story({
  args: {
    repositories: repositories.map(({ id, name }) => ({ id, name })),
    overview: overview.map(({ repositoryId, packages }) =>
      packages === 0 ? { repositoryId, packages, size: 0 } : { repositoryId, packages },
    ),
  },
  play: async ({ canvas }) => {
    await expect(labels(canvas)).toEqual([m.repositories(), m.packages()]);
    await expect(canvas.queryByText(/deb|rpm/)).not.toBeInTheDocument();
  },
});

// The actor may not read packages.
export const WithoutPackages = meta.story({
  args: { overview: undefined },
  play: async ({ canvas }) => {
    await expect(labels(canvas)).toEqual([m.repositories()]);
  },
});
