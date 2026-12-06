import { http, HttpResponse } from "msw";
import { expect, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { PackageDistributions } from "@/features/packages/components/package-distributions.tsx";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const repositoryId = "00000000-0000-4000-8000-000000000401";

const hello = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  distributions: ["stable", "testing"],
};

const name = "hello 2.10-3";

// The writes that the story's API received, as "PUT unstable" or "DELETE testing".
let writes: Array<string> = [];

function problem(status: number) {
  return HttpResponse.json(
    { type: "about:blank", title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The repository's distributions, and the publishes and unpublishes, which answer 204 or, for the
// distributions in failing, a problem of that status.
function api(failing: Partial<Record<string, number>> = {}) {
  const write = ({ request, params }: { request: Request; params: Record<string, unknown> }) => {
    const distribution = String(params["name"]);
    const status = failing[distribution];
    if (status !== undefined) {
      return problem(status);
    }
    writes.push(`${request.method} ${distribution}`);
    return new HttpResponse(null, { status: 204 });
  };
  return [
    http.get("/api/v1/repositories/:id/distributions", () =>
      HttpResponse.json({
        data: ["stable", "testing", "unstable"].map((distribution) => ({ name: distribution })),
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    http.get("/api/v1/repositories/:id/packages", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    http.put("/api/v1/repositories/:id/packages/:packageId/distributions/:name", write),
    http.delete("/api/v1/repositories/:id/packages/:packageId/distributions/:name", write),
  ];
}

// The list with the app's toasts, which report its publishes and unpublishes.
function ListWithToasts(props: ComponentProps<typeof PackageDistributions>) {
  return (
    <>
      <PackageDistributions {...props} />
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: PackageDistributions,
  args: {
    repositoryId,
    pkg: hello,
    canPublish: true,
    canUnpublish: true,
    canReadDistributions: true,
  },
  render: (args) => <ListWithToasts {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    writes = [];
    toastQueue.clear();
    msw.use(...api());
  },
});

// The rows once they have faded in.
async function shownRows(canvas: ReturnType<typeof within>) {
  const rows = () =>
    within(canvas.getByRole("grid", { name: m.packageDistributions() })).getAllByRole("row");
  await waitFor(async () => {
    await expect(rows().at(-1)).toBeVisible();
  });
  return rows();
}

// The distributions that the package is in, with Publish.
export const Published = meta.story({
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rows.map((row) => row.dataset["rowId"])).toEqual(["stable", "testing"]);
    await expect(
      await canvas.findByRole("button", { name: m.packagePublish() }),
    ).toBeInTheDocument();
  },
});

// Publish offers the repository's other distributions and publishes into the chosen one.
export const Publish = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.packagePublish() }));
    const items = await screen.findAllByRole("menuitem");
    await expect(items.map((item) => item.textContent)).toEqual(["unstable"]);
    await userEvent.click(items[0]);

    await expect(
      await screen.findByText(m.packagePublished({ name, distribution: "unstable" })),
    ).toBeVisible();
    await expect(writes).toEqual(["PUT unstable"]);
  },
});

// A publish that the API denies for the distribution says so.
export const PublishForbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(...api({ unstable: 403 }));
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.packagePublish() }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "unstable" }));

    await expect(
      await screen.findByText(m.packagePublishForbidden({ name, distribution: "unstable" })),
    ).toBeVisible();
  },
});

// Unpublish from a row's menu asks first, then unpublishes.
export const Unpublish = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.click(within(rows[1]).getByRole("checkbox"));
    await userEvent.click(canvas.getByRole("button", { name: m.packageUnpublish() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packageUnpublishTitle({ count: 1 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));

    await expect(
      await screen.findByText(m.packageUnpublished({ name, distribution: "testing" })),
    ).toBeVisible();
    await expect(writes).toEqual(["DELETE testing"]);
  },
});

// An unpublish that the API denies for the distribution says so.
export const UnpublishForbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(...api({ stable: 403 }));
  },
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await userEvent.click(within(rows[0]).getByRole("checkbox"));
    await userEvent.click(canvas.getByRole("button", { name: m.packageUnpublish() }));
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));

    await expect(
      await screen.findByText(m.packageUnpublishForbidden({ name, count: 1 })),
    ).toBeVisible();
  },
});

// A package in no distribution: the empty state offers Publish.
export const Empty = meta.story({
  args: { pkg: { ...hello, distributions: [] } },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.packageDistributionsEmpty())).toBeVisible();
    await expect(
      await canvas.findByRole("button", { name: m.packagePublish() }),
    ).toBeInTheDocument();
  },
});

// An actor that may neither publish nor unpublish sees the distributions only.
export const ReadOnly = meta.story({
  args: { canPublish: false, canUnpublish: false },
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(within(rows[0]).queryByRole("checkbox")).not.toBeInTheDocument();
    await expect(
      canvas.queryByRole("button", { name: m.packagePublish() }),
    ).not.toBeInTheDocument();
  },
});

// The empty state in German.
export const German = meta.story({
  args: { pkg: { ...hello, distributions: [] } },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByText(m.packageDistributionsEmpty({}, { locale: "de" })),
    ).toBeVisible();
    await expect(
      await canvas.findByRole("button", { name: m.packagePublish({}, { locale: "de" }) }),
    ).toBeInTheDocument();
  },
});
