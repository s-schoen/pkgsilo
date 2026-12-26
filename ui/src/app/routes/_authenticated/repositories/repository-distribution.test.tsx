import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { PackageResponseAllowedActionsItem } from "@/api/gen/client/model/packageResponseAllowedActionsItem.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { IndexResponse } from "@/api/gen/client/model/indexResponse.ts";
import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const day = 24 * 60 * 60 * 1000;

// internal, whose distributions the actor may read, change and delete.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description: "",
  allowedActions: Object.values(RepositoryResponseAllowedActionsItem),
};

const stable: DistributionResponse = {
  name: "stable",
  maxVersions: 0,
  createdBy: testIdentity.id,
  createdAt: new Date(Date.now() - 2 * day).toISOString(),
  updatedBy: testIdentity.id,
  updatedAt: new Date(Date.now() - day).toISOString(),
};

// Packages that the actor may do everything to.
const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  distributions: ["stable", "testing"],
  createdAt: new Date(Date.now() - 3 * day).toISOString(),
  allowedActions: Object.values(PackageResponseAllowedActionsItem),
};
const tool: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000502",
  name: "tool",
  version: "1.4.0-1",
  architecture: "all",
  distributions: ["stable"],
  createdAt: new Date(Date.now() - day).toISOString(),
  allowedActions: Object.values(PackageResponseAllowedActionsItem),
};
const other: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000503",
  name: "other",
  version: "1",
  distributions: ["testing"],
  allowedActions: Object.values(PackageResponseAllowedActionsItem),
};

const path = `/repositories/${internal.id}/distributions/stable`;

// The key that signs internal.
const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  allowedActions: [],
};

// stable's current index, signed by releases.
const signedIndex: IndexResponse = {
  version: 3,
  builtAt: new Date(Date.now() - day).toISOString(),
  signingKeyId: releases.id,
  fingerprint: releases.fingerprint,
  files: [
    { path: "InRelease", size: 2841, sha256: "a".repeat(64) },
    { path: "Release", size: 1987, sha256: "b".repeat(64) },
    { path: "main/binary-amd64/Packages.xz", size: 1332, sha256: "c".repeat(64) },
  ],
};

// The distributions, packages and index that the API has: the handlers answer them, the writes
// change them; an undefined index isn't built yet.
let distributions: Array<DistributionResponse> = [];
let stored: Array<PackageResponse> = [];
let index: IndexResponse | undefined;

// Answers with a problem of this status and type.
function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Failed", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The API's reads: the repository, the signing keys, the identities, the distributions, one of
// them, its index, and the packages, filtered by distribution, whose requests it records.
function reads(packageRequests: Array<string> = []) {
  return [
    getListRepositoriesMockHandler({
      data: [internal],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListSigningKeysMockHandler({
      data: [releases],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/repositories/:id/distributions", () =>
      HttpResponse.json({
        data: distributions,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    http.get("/api/v1/repositories/:id/distributions/:name", ({ params }) => {
      const distribution = distributions.find(({ name }) => name === params.name);
      if (params.id !== internal.id) {
        return problem(404, "https://pkgsilo/problems/repository-not-found");
      }
      if (distribution === undefined) {
        return problem(404, "https://pkgsilo/problems/distribution-not-found");
      }
      return HttpResponse.json({ data: distribution });
    }),
    http.get("/api/v1/repositories/:id/distributions/:name/index", () =>
      index === undefined
        ? problem(404, "https://pkgsilo/problems/distribution-not-found")
        : HttpResponse.json({ data: index }),
    ),
    http.get("/api/v1/repositories/:id/packages", ({ request }) => {
      packageRequests.push(request.url);
      const distribution = new URL(request.url).searchParams.get("distribution");
      return HttpResponse.json({
        data: stored.filter(
          (pkg) => distribution === null || (pkg.distributions ?? []).includes(distribution),
        ),
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  ];
}

// Answers an unpublish with 204, or with a problem of this status for the packages in failing, and
// records the unpublished packages' ids.
function unpublishes(unpublished: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete(
    "/api/v1/repositories/:id/packages/:packageId/distributions/:name",
    ({ params }) => {
      const packageId = String(params.packageId);
      const status = failing[packageId];
      if (status !== undefined) {
        return problem(status);
      }
      unpublished.push(`${packageId} ${String(params.name)}`);
      stored = stored.map((pkg) =>
        pkg.id === packageId
          ? { ...pkg, distributions: (pkg.distributions ?? []).filter((n) => n !== params.name) }
          : pkg,
      );
      return new HttpResponse(null, { status: 204 });
    },
  );
}

// The value of the sidebar's property with this label.
function property(label: string) {
  const term = screen.getAllByRole("term").find((element) => element.textContent === label);
  const row = term?.parentElement;
  if (row === undefined || row === null) {
    throw new Error(`no row for ${label}`);
  }
  return within(row).getByRole("definition");
}

async function findTitle() {
  return screen.findByRole("heading", { level: 1, name: "stable" });
}

// The ids of the packages that the page lists.
async function findPackages() {
  const grid = await screen.findByRole("grid", { name: m.packages() });
  return within(grid)
    .getAllByRole("row")
    .map((row) => row.dataset.rowId);
}

function rowOf(packageId: string) {
  const row = screen.getAllByRole("row").find((candidate) => candidate.dataset.rowId === packageId);
  if (row === undefined) {
    throw new Error(`no row for ${packageId}`);
  }
  return row;
}

// Unpublishes the package of this row from the distribution, through its context menu, and
// confirms.
async function unpublishRow(user: ReturnType<typeof userEvent.setup>, packageId: string) {
  await findPackages();
  await user.pointer({ keys: "[MouseRight]", target: rowOf(packageId) });
  await user.click(await screen.findByRole("menuitem", { name: m.packageUnpublish() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.distributionPackagesUnpublishTitle({ count: 1, distribution: "stable" }),
  });
  expect(
    within(dialog).getByText(m.distributionPackagesUnpublishDescription()),
  ).toBeInTheDocument();
  await user.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));
}

// Opens the ⋯ menu's Delete and confirms it.
async function deleteDistribution(user: ReturnType<typeof userEvent.setup>) {
  await findTitle();
  await user.click(screen.getByRole("button", { name: m.repositoryDistributionActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.repositoryDistributionDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.repositoryDistributionDeleteTitle({ name: "stable" }),
  });
  expect(within(dialog).getByText(m.repositoryDistributionDeleteDescription())).toBeInTheDocument();
  await user.click(within(dialog).getByRole("button", { name: m.repositoryDistributionDelete() }));
  return dialog;
}

describe("/repositories/$id/distributions/$name", () => {
  beforeEach(() => {
    toastQueue.clear();
    distributions = [stable, { name: "testing" }];
    stored = [hello, tool, other];
    index = signedIndex;
  });

  it("shows the distribution's properties and the packages published in it", async () => {
    const packageRequests: Array<string> = [];
    server.use(...signedIn(), ...reads(packageRequests));
    renderRoute(path);

    await findTitle();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.repositoryDistributionMaxVersions(),
      m.repositoryDistributionCreatedBy(),
      m.repositoryDistributionCreatedAt(),
      m.repositoryDistributionUpdatedBy(),
      m.repositoryDistributionUpdatedAt(),
    ]);
    expect(property(m.repositoryDistributionMaxVersions())).toHaveTextContent(
      m.repositoryDistributionMaxVersionsAll(),
    );
    await waitFor(() => {
      expect(property(m.repositoryDistributionCreatedBy())).toHaveTextContent(
        testIdentity.displayName,
      );
    });
    expect(property(m.repositoryDistributionCreatedAt())).toHaveTextContent("2 days ago");
    expect(await findPackages()).toEqual([hello.id, tool.id]);
    expect(
      packageRequests.every((url) => new URL(url).searchParams.get("distribution") === "stable"),
    ).toBe(true);
    const row = within(rowOf(hello.id));
    expect(row.getByText("2.10-3")).toBeInTheDocument();
    expect(row.getByText("amd64")).toBeInTheDocument();
    expect(row.getByRole("link", { name: /^hello/ })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}/packages/${hello.id}`,
    );
    expect(
      screen.getByRole("button", { name: m.repositoryDistributionActions() }),
    ).toBeInTheDocument();
  });

  it("links the breadcrumbs to the repositories and to the repository", async () => {
    server.use(...signedIn(), ...reads());
    renderRoute(path);

    await findTitle();
    const breadcrumbs = within(screen.getByRole("navigation", { name: m.breadcrumbs() }));
    expect(breadcrumbs.getByRole("link", { name: m.repositories() })).toHaveAttribute(
      "href",
      "/repositories",
    );
    expect(breadcrumbs.getByRole("link", { name: "internal" })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}`,
    );
    expect(breadcrumbs.getByText("stable")).toHaveAttribute("aria-current", "page");
  });

  it("leads from the distributions tab's row to the page", async () => {
    server.use(...signedIn(), ...reads());
    const user = userEvent.setup();
    const { router } = renderRoute(`/repositories/${internal.id}?tab=distributions`);

    const grid = await screen.findByRole("grid", { name: m.repositoryDistributions() });
    await user.click(within(grid).getByRole("link", { name: "stable" }));

    expect(await findTitle()).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(path);
  });

  it("shows the empty state for a distribution without packages", async () => {
    stored = [other];
    server.use(...signedIn(), ...reads());
    renderRoute(path);

    expect(await screen.findByText(m.distributionPackagesEmpty())).toBeInTheDocument();
  });

  it("shows no packages, and doesn't load them, without package:read", async () => {
    const packageRequests: Array<string> = [];
    server.use(
      permissions(allActions.filter((action) => !action.startsWith("package:"))),
      ...signedIn(),
      ...reads(packageRequests),
    );
    renderRoute(path);

    await findTitle();
    expect(screen.queryByRole("grid", { name: m.packages() })).not.toBeInTheDocument();
    expect(packageRequests).toEqual([]);
  });

  it("shows no ⋯ menu where the actor may neither change nor delete the distribution, and no unpublish without package:unpublish", async () => {
    stored = [hello, tool].map((pkg) => ({ ...pkg, allowedActions: [] }));
    // MSW takes the first handler of one server.use, so the repositories go before reads()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [
          {
            ...internal,
            allowedActions: internal.allowedActions?.filter(
              (action) =>
                action !== "repository:updateDistribution" &&
                action !== "repository:deleteDistribution",
            ),
          },
        ],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...reads(),
    );
    const user = userEvent.setup();
    renderRoute(path);

    await findTitle();
    await findPackages();
    expect(
      screen.queryByRole("button", { name: m.repositoryDistributionActions() }),
    ).not.toBeInTheDocument();
    // Without unpublish, the rows aren't selectable.
    expect(within(rowOf(hello.id)).queryByRole("checkbox")).not.toBeInTheDocument();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(hello.id) });
    expect(screen.queryByRole("menuitem", { name: m.packageUnpublish() })).not.toBeInTheDocument();
  });

  it.each([
    ["an unknown distribution", `/repositories/${internal.id}/distributions/sid`],
    [
      "an unknown repository",
      "/repositories/00000000-0000-4000-8000-000000000442/distributions/stable",
    ],
  ])("shows the page that doesn't exist for %s", async (_, unknown) => {
    server.use(...signedIn(), ...reads());
    renderRoute(unknown);

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("shows the page that doesn't exist for a repository that the actor can't read", async () => {
    // MSW takes the first handler of one server.use, so the repositories go before reads()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...reads(),
    );
    renderRoute(path);

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("unpublishes a package after a confirmation, says so, and drops it from the list", async () => {
    const unpublished: Array<string> = [];
    server.use(...signedIn(), ...reads(), unpublishes(unpublished));
    const user = userEvent.setup();
    renderRoute(path);

    await unpublishRow(user, hello.id);

    expect(
      await screen.findByText(
        m.packageUnpublished({ name: "hello 2.10-3", distribution: "stable" }),
      ),
    ).toBeInTheDocument();
    expect(unpublished).toEqual([`${hello.id} stable`]);
    await waitFor(async () => {
      expect(await findPackages()).toEqual([tool.id]);
    });
  });

  it("says so when the actor may not unpublish the package from the distribution", async () => {
    server.use(...signedIn(), ...reads(), unpublishes([], { [hello.id]: 403 }));
    const user = userEvent.setup();
    renderRoute(path);

    await unpublishRow(user, hello.id);

    expect(
      await screen.findByText(
        m.distributionPackagesUnpublishForbidden({ count: 1, distribution: "stable" }),
      ),
    ).toBeInTheDocument();
    expect(await findPackages()).toEqual([hello.id, tool.id]);
  });

  it("unpublishes several packages and says which failed", async () => {
    const unpublished: Array<string> = [];
    server.use(...signedIn(), ...reads(), unpublishes(unpublished, { [tool.id]: 500 }));
    const user = userEvent.setup();
    renderRoute(path);

    await findPackages();
    for (const id of [hello.id, tool.id]) {
      await user.click(within(rowOf(id)).getByRole("checkbox"));
    }
    await user.click(screen.getByRole("button", { name: m.packageUnpublish() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.distributionPackagesUnpublishTitle({ count: 2, distribution: "stable" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));

    expect(
      await screen.findByText(
        m.distributionPackagesUnpublishedPartly({
          unpublished: 1,
          count: 2,
          distribution: "stable",
        }),
      ),
    ).toBeInTheDocument();
    expect(unpublished).toEqual([`${hello.id} stable`]);
    await waitFor(async () => {
      expect(await findPackages()).toEqual([tool.id]);
    });
  });

  it("promotes a package into another distribution, and keeps it in this one", async () => {
    const changes: Array<unknown> = [];
    server.use(
      ...signedIn(),
      ...reads(),
      http.post("/api/v1/repositories/:id/packages/publications", async ({ request }) => {
        changes.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(path);

    await findPackages();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(tool.id) });
    await user.click(await screen.findByRole("menuitem", { name: m.packagesPromoteTo() }));
    const dialog = await screen.findByRole("dialog", {
      name: m.packagesPromoteTitle({ count: 1, distribution: "stable" }),
    });
    await user.click(
      within(dialog).getByRole("button", { name: new RegExp(m.packagesPublishDistribution()) }),
    );
    // This distribution isn't offered.
    expect(await screen.findAllByRole("option")).toHaveLength(1);
    await user.click(screen.getByRole("option", { name: "testing" }));
    await user.click(within(dialog).getByRole("button", { name: m.packagesPromote() }));

    expect(
      await screen.findByText(
        m.packagePublished({ name: "tool 1.4.0-1", distribution: "testing" }),
      ),
    ).toBeInTheDocument();
    expect(changes).toEqual([{ distribution: "testing", publish: [tool.id] }]);
    expect(await findPackages()).toEqual([hello.id, tool.id]);
  });

  it.each([
    ["repository:updateDistribution", m.repositoryDistributionChangeMaxVersions],
    ["repository:deleteDistribution", m.repositoryDistributionDelete],
  ] as const)("offers in the ⋯ menu only what %s allows", async (action, label) => {
    // MSW takes the first handler of one server.use, so the repositories go before reads()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [{ ...internal, allowedActions: ["repository:readDistributions", action] }],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...reads(),
    );
    const user = userEvent.setup();
    renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("button", { name: m.repositoryDistributionActions() }));
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual([label()]);
  });

  it("changes how many versions the distribution keeps, and shows it on the page and in the distributions", async () => {
    const patches: Array<unknown> = [];
    let lists = 0;
    server.use(
      ...signedIn(),
      http.get("/api/v1/repositories/:id/distributions", () => {
        lists += 1;
      }),
      ...reads(),
      http.patch("/api/v1/repositories/:id/distributions/:name", async ({ request }) => {
        const body = (await request.json()) as { maxVersions: number };
        patches.push(body);
        const changed = { ...stable, ...body, updatedAt: new Date().toISOString() };
        distributions = distributions.map((row) => (row.name === "stable" ? changed : row));
        return HttpResponse.json({ data: changed });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("button", { name: m.repositoryDistributionActions() }));
    await user.click(
      await screen.findByRole("menuitem", { name: m.repositoryDistributionChangeMaxVersions() }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: m.repositoryDistributionChangeMaxVersions(),
    });
    const input = within(dialog).getByRole("textbox", {
      name: m.repositoryDistributionMaxVersions(),
    });
    expect(input).toHaveValue("0");
    await user.clear(input);
    await user.type(input, "3");
    const before = lists;
    await user.click(
      within(dialog).getByRole("button", {
        name: m.repositoryDistributionChangeMaxVersionsSubmit(),
      }),
    );

    expect(
      await screen.findByText(
        m.repositoryDistributionMaxVersionsChanged({ name: "stable", count: 3 }),
      ),
    ).toBeInTheDocument();
    expect(patches).toEqual([{ maxVersions: 3 }]);
    expect(property(m.repositoryDistributionMaxVersions())).toHaveTextContent("3");

    // The repository's distributions have loaded again by the time their tab shows.
    await router.navigate({ to: `/repositories/${internal.id}?tab=distributions` });
    await screen.findByRole("grid", { name: m.repositoryDistributions() });
    await waitFor(() => {
      expect(lists).toBeGreaterThan(before);
    });
  });

  it("deletes the distribution after a confirmation and goes to the repository's distributions", async () => {
    const deleted: Array<string> = [];
    server.use(
      ...signedIn(),
      ...reads(),
      http.delete("/api/v1/repositories/:id/distributions/:name", ({ params }) => {
        deleted.push(String(params.name));
        distributions = distributions.filter(({ name }) => name !== params.name);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    await deleteDistribution(user);

    expect(
      await screen.findByText(m.repositoryDistributionDeleted({ name: "stable" })),
    ).toBeInTheDocument();
    expect(deleted).toEqual(["stable"]);
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/repositories/${internal.id}`);
    });
    expect(router.state.location.search).toEqual({ tab: "distributions" });
    const grid = await screen.findByRole("grid", { name: m.repositoryDistributions() });
    await waitFor(() => {
      expect(within(grid).queryByRole("row", { name: "stable" })).not.toBeInTheDocument();
    });

    // Back on the deleted distribution's page, it isn't shown from the cache.
    await router.navigate({ to: path });
    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("stays on the page when the delete failed", async () => {
    server.use(
      ...signedIn(),
      ...reads(),
      http.delete("/api/v1/repositories/:id/distributions/:name", () => problem(500)),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    const dialog = await deleteDistribution(user);

    expect(
      await screen.findByText(m.repositoryDistributionsDeleteFailed({ count: 1 })),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(path);
    expect(dialog).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(await findTitle()).toBeInTheDocument();
  });

  it("shows the current index: its version, build time, signer and files", async () => {
    server.use(...signedIn(), ...reads());
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("tab", { name: m.distributionIndex() }));

    expect(router.state.location.search).toEqual({ tab: "index" });
    const panel = within(await screen.findByRole("tabpanel"));
    expect(property(m.distributionIndexVersion())).toHaveTextContent("3");
    expect(property(m.distributionIndexBuiltAt())).toHaveTextContent("yesterday");
    await waitFor(() => {
      expect(property(m.distributionIndexSigningKey())).toHaveTextContent("releases");
    });
    expect(property(m.distributionIndexSigningKey())).toHaveTextContent(
      "0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567",
    );
    const grid = panel.getByRole("grid", { name: m.distributionIndexFiles() });
    expect(
      within(grid)
        .getAllByRole("row")
        .map((row) => row.dataset.rowId),
    ).toEqual(["InRelease", "Release", "main/binary-amd64/Packages.xz"]);
    expect(within(grid).getByText("2.8 kB")).toBeInTheDocument();
    expect(within(grid).getAllByText("aaaaaaaaaaaa")).not.toHaveLength(0);
  });

  it("shows an unsigned index as Unsigned, and one that isn't built yet as missing", async () => {
    index = { ...signedIndex, signingKeyId: null, fingerprint: null };
    server.use(...signedIn(), ...reads());
    const { router } = renderRoute(`${path}?tab=index`);

    await findTitle();
    expect(property(m.distributionIndexSigningKey())).toHaveTextContent(m.repositoryUnsigned());

    index = undefined;
    await router.navigate({ to: `/repositories/${internal.id}/distributions/testing?tab=index` });
    expect(await screen.findByText(m.distributionIndexMissing())).toBeInTheDocument();
  });

  it("sets up apt in the Use tab, with copy buttons and a placeholder for the API key", async () => {
    server.use(...signedIn(), ...reads());
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    renderRoute(`${path}?tab=use`);

    await findTitle();
    const origin = window.location.origin;
    expect(screen.getByRole("heading", { level: 3, name: m.distributionUseApt() })).toBeVisible();
    expect(screen.queryByText(m.distributionUseUnsignedDeb())).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: m.distributionUseCopyCommand() }));
    expect(writeText).toHaveBeenLastCalledWith(
      expect.stringContaining(
        `-u 'token:${m.distributionUseApiKeyPlaceholder()}' -o /etc/apt/keyrings/internal.asc ${origin}/repos/internal/key.asc`,
      ),
    );
    await user.click(
      screen.getByRole("button", {
        name: m.distributionUseCopyFile({ path: "/etc/apt/sources.list.d/internal.sources" }),
      }),
    );
    expect(writeText).toHaveBeenLastCalledWith(
      `Types: deb\nURIs: ${origin}/repos/internal\nSuites: stable\nComponents: main\nSigned-By: /etc/apt/keyrings/internal.asc\n`,
    );
    expect(
      screen.getByRole("button", {
        name: m.distributionUseCopyFile({ path: "/etc/apt/auth.conf.d/internal.conf" }),
      }),
    ).toBeInTheDocument();
  });

  it("warns in the Use tab of an unsigned distribution, which apt trusts", async () => {
    index = { ...signedIndex, signingKeyId: null, fingerprint: null };
    server.use(...signedIn(), ...reads());
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    renderRoute(`${path}?tab=use`);

    expect(await screen.findByText(m.distributionUseUnsignedDeb())).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: m.distributionUseCopyCommand() }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: m.distributionUseCopyFile({ path: "/etc/apt/sources.list.d/internal.sources" }),
      }),
    );
    expect(writeText).toHaveBeenLastCalledWith(expect.stringContaining("Trusted: yes\n"));
  });

  it("sets up dnf and zypper for an rpm repository", async () => {
    // MSW takes the first handler of one server.use, so the repositories go before reads()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [{ ...internal, name: "internal-el9", format: "rpm" }],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...reads(),
    );
    renderRoute(`${path}?tab=use`);

    await findTitle();
    expect(screen.getByRole("heading", { level: 3, name: m.distributionUseDnf() })).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 3, name: m.distributionUseZypper() }),
    ).toBeVisible();
    for (const file of [
      "/etc/yum.repos.d/internal-el9-stable.repo",
      "/etc/zypp/credentials.d/internal-el9-stable",
      "/etc/zypp/repos.d/internal-el9-stable.repo",
    ]) {
      expect(
        screen.getByRole("button", { name: m.distributionUseCopyFile({ path: file }) }),
      ).toBeInTheDocument();
    }
  });

  it("shows no Use tab without repository:pull, and selects the first tab for ?tab=use", async () => {
    // MSW takes the first handler of one server.use, so the repositories go before reads()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [
          {
            ...internal,
            allowedActions: internal.allowedActions?.filter(
              (action) => action !== "repository:pull",
            ),
          },
        ],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...reads(),
    );
    renderRoute(`${path}?tab=use`);

    await findTitle();
    expect(screen.getByRole("tab", { name: m.distributionIndex() })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: m.distributionUse() })).not.toBeInTheDocument();
    expect(screen.getByRole("tab", { name: m.packages() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });
});
