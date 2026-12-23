import { http, HttpResponse } from "msw";
import { expect, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { DistributionPackages } from "@/features/packages/components/distribution-packages.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ComponentProps } from "react";

const repositoryId = "00000000-0000-4000-8000-000000000401";

const day = 24 * 60 * 60 * 1000;

const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  summary: "example package based on GNU hello",
  distributions: ["stable", "testing"],
  createdAt: new Date(Date.now() - 3 * day).toISOString(),
  allowedActions: ["package:unpublish"],
};

const tool: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000502",
  name: "tool",
  version: "1.4.0-1",
  architecture: "all",
  distributions: ["stable"],
  createdAt: new Date(Date.now() - day).toISOString(),
  allowedActions: ["package:unpublish"],
};

// The packages in the distribution, which the list handler answers.
let stored: Array<PackageResponse> = [];

// The unpublishes that the story's API received, by package id.
let unpublished: Array<string> = [];

function problem(status: number) {
  return HttpResponse.json(
    { type: "about:blank", title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The repository's distributions, the distribution's packages (stored), and the unpublishes, which answer 204 or, for the packages
// in failing, a problem of that status.
function api(failing: Partial<Record<string, number>> = {}) {
  return [
    http.get("/api/v1/repositories/:id/distributions", () =>
      HttpResponse.json({
        data: [{ name: "stable" }, { name: "testing" }],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    http.get("/api/v1/repositories/:id/packages", () =>
      HttpResponse.json({ data: stored, pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    http.delete(
      "/api/v1/repositories/:id/packages/:packageId/distributions/:name",
      ({ params }) => {
        const packageId = String(params["packageId"]);
        const status = failing[packageId];
        if (status !== undefined) {
          return problem(status);
        }
        unpublished.push(packageId);
        stored = stored.filter((pkg) => pkg.id !== packageId);
        return new HttpResponse(null, { status: 204 });
      },
    ),
  ];
}

// The list with the app's toasts, which report its unpublishes.
function ListWithToasts(props: ComponentProps<typeof DistributionPackages>) {
  return (
    <>
      <DistributionPackages {...props} />
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: DistributionPackages,
  args: {
    repositoryId,
    distribution: "stable",
    canUnpublish: (pkg) => pkg.allowedActions?.includes("package:unpublish") ?? false,
    canPublish: () => false,
    canReadDistributions: true,
  },
  render: (args) => <ListWithToasts {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    stored = [hello, tool];
    unpublished = [];
    toastQueue.clear();
    msw.use(...api());
  },
});

// The rows once they have faded in.
async function shownRows(canvas: ReturnType<typeof within>) {
  const rows = () => within(canvas.getByRole("grid", { name: m.packages() })).getAllByRole("row");
  await waitFor(async () => {
    await expect(rows().at(-1)).toBeVisible();
  });
  return rows();
}

// Unpublishes the selected rows' packages through the toolbar, after the confirmation.
async function unpublishSelected(
  canvas: ReturnType<typeof within>,
  userEvent: { click: (element: Element) => Promise<void> },
  count: number,
) {
  await userEvent.click(canvas.getByRole("button", { name: m.packageUnpublish() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.distributionPackagesUnpublishTitle({ count, distribution: "stable" }),
  });
  await expect(
    within(dialog).getByText(m.distributionPackagesUnpublishDescription()),
  ).toBeInTheDocument();
  await userEvent.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));
}

// The packages in the distribution, each linking to its page.
export const Packages = meta.story({
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rows.map((row) => row.dataset["rowId"])).toEqual([hello.id, tool.id]);
    await expect(within(rows[0]).getByRole("link")).toHaveAttribute(
      "href",
      `/repositories/${repositoryId}/packages/${hello.id}`,
    );
  },
});

// Unpublish asks first, then unpublishes the package from the distribution.
export const Unpublish = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.click(within(rows[0]).getByRole("checkbox"));
    await unpublishSelected(canvas, userEvent, 1);

    await expect(
      await screen.findByText(
        m.packageUnpublished({ name: "hello 2.10-3", distribution: "stable" }),
      ),
    ).toBeVisible();
    await expect(unpublished).toEqual([hello.id]);
  },
});

// Unpublishing several says how many left the distribution.
export const UnpublishMany = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    for (const row of rows) {
      await userEvent.click(within(row).getByRole("checkbox"));
    }
    await unpublishSelected(canvas, userEvent, 2);

    await expect(
      await screen.findByText(
        m.distributionPackagesUnpublished({ count: 2, distribution: "stable" }),
      ),
    ).toBeVisible();
  },
});

// An unpublish that the API denies says so.
export const UnpublishForbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(...api({ [hello.id]: 403 }));
  },
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.click(within(rows[0]).getByRole("checkbox"));
    await unpublishSelected(canvas, userEvent, 1);

    await expect(
      await screen.findByText(
        m.distributionPackagesUnpublishForbidden({ count: 1, distribution: "stable" }),
      ),
    ).toBeVisible();
  },
});

// "Promote to…" offers the other distributions, but not this one.
export const PromoteTo = meta.story({
  args: { canPublish: () => true },
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    for (const row of rows) {
      await userEvent.click(within(row).getByRole("checkbox"));
    }
    await userEvent.click(await canvas.findByRole("button", { name: m.packagesPromoteTo() }));

    const dialog = await screen.findByRole("dialog", {
      name: m.packagesPromoteTitle({ count: 2, distribution: "stable" }),
    });
    await userEvent.click(
      within(dialog).getByRole("button", { name: new RegExp(m.packagesPublishDistribution()) }),
    );
    const options = await screen.findAllByRole("option");
    await expect(options.map((option) => option.textContent)).toEqual(["testing"]);
    await userEvent.click(options[0]);
  },
});

// A package that the actor may not unpublish isn't selectable; without any, no row is.
export const ReadOnly = meta.story({
  args: { canUnpublish: () => false },
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(within(rows[0]).queryByRole("checkbox")).not.toBeInTheDocument();
    await expect(
      canvas.queryByRole("button", { name: m.packageUnpublish() }),
    ).not.toBeInTheDocument();
  },
});

// A distribution without packages.
export const Empty = meta.story({
  beforeEach: () => {
    stored = [];
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.distributionPackagesEmpty())).toBeVisible();
  },
});

// The empty state in German.
export const German = meta.story({
  beforeEach: () => {
    stored = [];
  },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByText(m.distributionPackagesEmpty({}, { locale: "de" })),
    ).toBeVisible();
  },
});
