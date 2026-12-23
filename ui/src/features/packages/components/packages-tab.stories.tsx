import { http, HttpResponse } from "msw";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { PackagesTab } from "@/features/packages/components/packages-tab.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { ComponentProps } from "react";

const repositoryId = "00000000-0000-4000-8000-000000000401";

const day = 24 * 60 * 60 * 1000;

function daysAgo(days: number) {
  return new Date(Date.now() - days * day).toISOString();
}

// The packages in the API's order: by name, then the newest version first, then by architecture,
// which isn't the order of their ids.
const packages: Array<PackageResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000503",
    name: "curl",
    version: "8.10.1-1",
    architecture: "amd64",
    summary: "command line tool for transferring data with URL syntax",
    createdAt: daysAgo(2),
    allowedActions: ["package:delete", "package:download"],
  },
  {
    id: "00000000-0000-4000-8000-000000000502",
    name: "hello",
    version: "2.10-3",
    architecture: "amd64",
    summary: "example package based on GNU hello",
    createdAt: daysAgo(5),
    allowedActions: ["package:delete", "package:download"],
  },
  {
    id: "00000000-0000-4000-8000-000000000501",
    name: "hello",
    version: "2.9-1",
    architecture: "arm64",
    summary: "example package based on GNU hello",
    createdAt: daysAgo(30),
    allowedActions: ["package:delete", "package:download"],
  },
];

// The packages that the story's API has: the list answers them, the deletes drop from them.
let stored: Array<PackageResponse> = [];

function problem(status: number) {
  return HttpResponse.json(
    { type: "about:blank", title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers the repository's packages with stored.
function listPackages() {
  return http.get("/api/v1/repositories/:id/packages", () =>
    HttpResponse.json({
      data: stored,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  );
}

// Answers a delete with 204, or with a problem of this status.
function deletePackage(status?: number) {
  return http.delete("/api/v1/repositories/:id/packages/:packageId", ({ params }) => {
    if (status !== undefined) {
      return problem(status);
    }
    stored = stored.filter((pkg) => pkg.id !== params["packageId"]);
    return new HttpResponse(null, { status: 204 });
  });
}

// The tab with the app's toasts, which report its deletes.
function TabWithToasts(props: ComponentProps<typeof PackagesTab>) {
  return (
    <>
      <PackagesTab {...props} />
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: PackagesTab,
  args: {
    repositoryId,
    format: "deb" as const,
    canUpload: true,
    canReadDistributions: false,
    canDelete: fn(() => true),
    canPublish: fn<(pkg: PackageResponse) => boolean>(() => false),
  },
  render: (args) => <TabWithToasts {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    stored = [...packages];
    toastQueue.clear();
    msw.use(listPackages(), deletePackage());
  },
});

// The rows once they have loaded and faded in. The grid is found anew each time, since the one
// that shows the placeholders while the rows load is replaced.
async function shownRows(canvas: ReturnType<typeof within>) {
  const rows = () => within(canvas.getByRole("grid", { name: m.packages() })).getAllByRole("row");
  await waitFor(async () => {
    await expect(rows().at(-1)).toBeVisible();
  });
  return rows();
}

function rowIds(rows: Array<HTMLElement>) {
  return rows.map((row) => row.dataset["rowId"]);
}

// The packages in the API's order, with their summaries, versions, architectures and upload times;
// the search keeps the packages whose name matches.
export const Packages = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await expect(rowIds(rows)).toEqual(packages.map((pkg) => pkg.id));
    await expect(within(rows[2]).getByText("2.9-1")).toBeVisible();
    await expect(within(rows[2]).getByText("arm64")).toBeVisible();

    await userEvent.type(canvas.getByRole("searchbox", { name: m.dataTableSearch() }), "hello");

    await waitFor(async () => {
      await expect(rowIds(await shownRows(canvas))).toEqual([packages[1].id, packages[2].id]);
    });
  },
});

// A repository without packages, whose empty state offers the upload.
export const Empty = meta.story({
  beforeEach: () => {
    stored = [];
  },
  play: async ({ canvas, userEvent }) => {
    await expect(await canvas.findByText(m.packagesEmpty())).toBeVisible();

    // The toolbar's and the empty state's, which comes last.
    const buttons = canvas.getAllByRole("button", { name: m.packageUpload() });
    await userEvent.click(buttons[buttons.length - 1]);

    const dialog = await screen.findByRole("dialog", { name: m.packageUpload() });
    // The dialog fades in.
    await waitFor(async () => {
      await expect(dialog).toBeVisible();
    });
  },
});

// Upload, in the toolbar, opens the dialog that uploads a package.
export const Upload = meta.story({
  play: async ({ canvas, userEvent }) => {
    await shownRows(canvas);

    await userEvent.click(canvas.getByRole("button", { name: m.packageUpload() }));

    const dialog = await screen.findByRole("dialog", { name: m.packageUpload() });
    await waitFor(async () => {
      await expect(dialog).toBeVisible();
    });
  },
});

// The packages with their distributions: the first is published, the second in no distribution, and
// the third's are hidden, so that it doesn't count as unpublished.
const withDistributions: Array<PackageResponse> = [
  { ...packages[0], distributions: ["bookworm"] },
  { ...packages[1], distributions: [] },
  packages[2],
];

// The Filters popover keeps the packages in no distribution.
export const Unpublished = meta.story({
  beforeEach: () => {
    stored = withDistributions;
  },
  play: async ({ canvas, userEvent }) => {
    await shownRows(canvas);

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableFilters() }));
    await userEvent.click(
      await screen.findByRole("option", { name: m.packageUnpublishedFilter() }),
    );
    await userEvent.keyboard("{Escape}");

    await waitFor(async () => {
      await expect(rowIds(await shownRows(canvas))).toEqual([packages[1].id]);
    });
  },
});

// The filter, controlled as by the URL, matches none of the packages: the list says so, and Clear
// filters reports the change.
export const NoneUnpublished = meta.story({
  args: {
    filterState: { globalFilter: "", selectFilters: { publication: ["unpublished"] } },
    onFilterStateChange: fn(),
  },
  beforeEach: () => {
    stored = [withDistributions[0]];
  },
  play: async ({ args, canvas, userEvent }) => {
    await expect(await canvas.findByText(m.dataTableNoMatches())).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableClearFilters() }));
    await expect(args.onFilterStateChange).toHaveBeenCalledWith(
      expect.objectContaining({ selectFilters: {} }),
    );
  },
});

// Without distributions that the actor may read, there's no filter.
export const DistributionsHidden = meta.story({
  play: async ({ canvas }) => {
    await shownRows(canvas);
    await expect(canvas.queryByRole("button", { name: m.dataTableFilters() })).toBeNull();
  },
});

// An actor that may neither delete nor upload a package sees the rows without selection, Delete
// or Upload, and the empty state without Upload.
export const ReadOnly = meta.story({
  args: { canUpload: false, canDelete: fn(() => false) },
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(within(rows[0]).queryByRole("checkbox")).toBeNull();
    await expect(canvas.queryByRole("button", { name: m.packageUpload() })).toBeNull();
  },
});

// The user deletes a package from its row's menu, after a confirmation: a toast says so, and the
// row leaves.
export const Delete = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.pointer({ keys: "[MouseRight]", target: rows[2] });
    await userEvent.click(await screen.findByRole("menuitem", { name: m.packageDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packagesDeleteTitle({ count: 1 }),
    });
    // The dialog fades in.
    await waitFor(async () => {
      await expect(within(dialog).getByText(m.packagesDeleteDescription())).toBeVisible();
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.packageDelete() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.packageDeleted({ name: "hello 2.9-1" }) }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(rowIds(await shownRows(canvas))).toEqual([packages[0].id, packages[1].id]);
    });
  },
});

// A denied delete puts the package back, and a toast says that the actor may not delete it.
export const DeleteForbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(deletePackage(403));
  },
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.click(within(rows[0]).getByRole("checkbox"));
    await userEvent.click(canvas.getByRole("button", { name: m.packageDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packagesDeleteTitle({ count: 1 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.packageDelete() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.packagesDeleteForbidden({ count: 1 }) }),
    ).toBeVisible();
    await expect(rowIds(await shownRows(canvas))).toEqual(packages.map((pkg) => pkg.id));
  },
});

// "Publish to…" publishes the selected packages that the actor may publish into a distribution, from
// a dialog that counts them; rows are selectable for it without Delete too.
export const PublishTo = meta.story({
  args: {
    canReadDistributions: true,
    canDelete: fn(() => false),
    canPublish: fn((pkg) => pkg.id !== packages[0].id),
  },
  beforeEach: ({ msw }) => {
    msw.use(
      http.get("/api/v1/repositories/:id/distributions", () =>
        HttpResponse.json({
          data: [{ name: "stable" }],
          pagination: { offset: 0, limit: 100, nextOffset: null },
        }),
      ),
    );
  },
  play: async ({ canvas, userEvent }) => {
    await shownRows(canvas);
    await waitFor(async () => {
      await expect(within((await shownRows(canvas))[0]).getByRole("checkbox")).toBeInTheDocument();
    });
    for (const row of await shownRows(canvas)) {
      await userEvent.click(within(row).getByRole("checkbox"));
    }
    await expect(canvas.queryByRole("button", { name: m.packageDelete() })).toBeNull();
    await userEvent.click(canvas.getByRole("button", { name: m.packagesPublishTo() }));

    await expect(
      await screen.findByRole("dialog", { name: m.packagesPublishTitle({ count: 2 }) }),
    ).toBeInTheDocument();
  },
});

// In German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByRole("grid", { name: m.packages({}, { locale: "de" }) }),
    ).toBeVisible();
    await shownRows(canvas);
  },
});
