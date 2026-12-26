import { http, HttpResponse } from "msw";
import { expect, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { PackageDistributions } from "@/features/packages/components/package-distributions.tsx";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const repositoryId = "00000000-0000-4000-8000-000000000401";

// An identity that the actor may read, and the id of one that it may not.
const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};
const unreadableId = "00000000-0000-4000-8000-0000000000ff";

const twoDaysAgo = new Date(Date.now() - 2 * 24 * 60 * 60 * 1000).toISOString();

const hello = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  distributions: ["stable", "testing"],
  publications: [
    { distribution: "stable", createdBy: ada.id, createdAt: twoDaysAgo },
    { distribution: "testing", createdBy: ada.id, createdAt: twoDaysAgo },
  ],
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
    getListIdentitiesMockHandler({
      data: [ada],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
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

// The distributions that the package is in, with who published it there and when, and Publish.
export const Published = meta.story({
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rows.map((row) => row.dataset["rowId"])).toEqual(["stable", "testing"]);
    await waitFor(async () => {
      await expect(rows[0]).toHaveTextContent(ada.displayName);
    });
    await expect(rows[0]).toHaveTextContent("2 days ago");
    await expect(
      await canvas.findByRole("button", { name: m.packagePublish() }),
    ).toBeInTheDocument();
  },
});

// A distribution that the package was published into before pkgsilo recorded who did it has no
// chips, one published by an identity that the actor can't read says so, and pkgsilo has its name.
export const UnknownPublisher = meta.story({
  args: {
    pkg: {
      ...hello,
      distributions: ["old", "stable", "testing"],
      publications: [
        { distribution: "old", createdBy: null, createdAt: null },
        { distribution: "stable", createdBy: unreadableId, createdAt: twoDaysAgo },
        { distribution: "testing", createdBy: PKGSILO_ID, createdAt: twoDaysAgo },
      ],
    },
  },
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rows[0]).toHaveTextContent("old");
    await expect(rows[0]).not.toHaveTextContent(m.identityUnknown());
    await expect(rows[1]).toHaveTextContent(m.identityUnknown());
    await expect(rows[2]).toHaveTextContent("pkgsilo");
  },
});

// An actor that may read the distributions, but not who published the package, sees their names.
export const HiddenPublishers = meta.story({
  args: { pkg: { ...hello, publications: undefined } },
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rows.map((row) => row.dataset["rowId"])).toEqual(["stable", "testing"]);
    await expect(rows[0]).not.toHaveTextContent(ada.displayName);
    await expect(rows[0]).not.toHaveTextContent(m.identityUnknown());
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

// A publish into a distribution that wouldn't keep the version says so, with its limit.
export const PublishVersionTooOld = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.put("/api/v1/repositories/:id/packages/:packageId/distributions/:name", () =>
        HttpResponse.json(
          {
            type: "https://pkgsilo/problems/version-too-old",
            title: "Version too old",
            status: 409,
            name: hello.name,
            version: hello.version,
            distribution: "unstable",
            maxVersions: 3,
          },
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.packagePublish() }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "unstable" }));

    await expect(
      await screen.findByText(m.packagePublishTooOld({ name, distribution: "unstable", count: 3 })),
    ).toBeVisible();
  },
});

// The API leaves out a name or version that the actor may not read: the message then doesn't name
// the package.
export const PublishVersionTooOldUnnamed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.put("/api/v1/repositories/:id/packages/:packageId/distributions/:name", () =>
        HttpResponse.json(
          {
            type: "https://pkgsilo/problems/version-too-old",
            title: "Version too old",
            status: 409,
            name: hello.name,
            distribution: "unstable",
            maxVersions: 3,
          },
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.packagePublish() }));
    await userEvent.click(await screen.findByRole("menuitem", { name: "unstable" }));

    await expect(
      await screen.findByText(
        m.packagePublishTooOldUnnamed({ distribution: "unstable", count: 3 }),
      ),
    ).toBeVisible();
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
  args: { pkg: { ...hello, distributions: [], publications: [] } },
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
  args: { pkg: { ...hello, distributions: [], publications: [] } },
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
