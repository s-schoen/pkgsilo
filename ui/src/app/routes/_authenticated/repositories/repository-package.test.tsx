import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { PackageResponseAllowedActionsItem } from "@/api/gen/client/model/packageResponseAllowedActionsItem.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { getGetPackageDependenciesMockHandler } from "@/api/gen/client/packages/packages.msw.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const day = 24 * 60 * 60 * 1000;

// internal, whose distributions the actor may read too.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description: "",
  allowedActions: Object.values(RepositoryResponseAllowedActionsItem),
};

const sha256 = "a".repeat(32) + "b".repeat(32);

// A package that the actor may do everything to, published in stable and testing.
const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  filename: "hello_2.10-3_amd64.deb",
  size: 53_248,
  sha256,
  summary: "example package based on GNU hello",
  description: "The GNU hello program produces a familiar, friendly greeting.\n\n It's an example.",
  maintainer: "Santiago Vila <sanvila@debian.org>",
  homepage: "https://www.gnu.org/software/hello/",
  distributions: ["stable", "testing"],
  publications: [
    {
      distribution: "stable",
      createdBy: testIdentity.id,
      createdAt: new Date(Date.now() - 2 * day).toISOString(),
    },
    { distribution: "testing", createdBy: null, createdAt: null },
  ],
  createdBy: testIdentity.id,
  createdAt: new Date(Date.now() - 3 * day).toISOString(),
  allowedActions: Object.values(PackageResponseAllowedActionsItem),
};

const path = `/repositories/${internal.id}/packages/${hello.id}`;

// The packages that the API has: the list handler answers them, the writes change them.
let stored: Array<PackageResponse> = [];

// The names of the repository's distributions that the API has.
let distributionNames: Array<string> = [];

const dependenciesPath = "/api/v1/repositories/:id/packages/:packageId/dependencies";

// Answers with a problem of this status and type.
function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Failed", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The API's lists: the repository, the identities, its distributions (distributionNames), the
// dependencies of every package, and its packages (stored), whose requests it records.
function lists(requests: Array<string> = []) {
  return [
    getListRepositoriesMockHandler({
      data: [internal],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListSigningKeysMockHandler({
      data: [],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/repositories/:id/distributions", () =>
      HttpResponse.json({
        data: distributionNames.map((name) => ({ name })),
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    getGetPackageDependenciesMockHandler({
      data: { dependencies: [{ kind: "depends", items: ["libc6 (>= 2.34)"] }] },
    }),
    http.get("/api/v1/repositories/:id/packages", ({ request }) => {
      requests.push(request.url);
      return HttpResponse.json({
        data: stored,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  ];
}

// Changes the distributions of the stored package packageId.
function setDistributions(packageId: string, change: (names: Array<string>) => Array<string>) {
  stored = stored.map((pkg) =>
    pkg.id === packageId ? { ...pkg, distributions: change(pkg.distributions ?? []) } : pkg,
  );
}

// Answers a publish with 204, or with a problem of this status for the distributions in failing,
// and records the distributions published into.
function publishes(published: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.put(
    "/api/v1/repositories/:id/packages/:packageId/distributions/:name",
    ({ params }) => {
      const name = String(params.name);
      const status = failing[name];
      if (status !== undefined) {
        return problem(status);
      }
      published.push(name);
      setDistributions(String(params.packageId), (names) => [...names, name]);
      return new HttpResponse(null, { status: 204 });
    },
  );
}

// Answers an unpublish with 204, or with a problem of this status for the distributions in failing,
// and records the distributions unpublished from.
function unpublishes(unpublished: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete(
    "/api/v1/repositories/:id/packages/:packageId/distributions/:name",
    ({ params }) => {
      const name = String(params.name);
      const status = failing[name];
      if (status !== undefined) {
        return problem(status);
      }
      unpublished.push(name);
      setDistributions(String(params.packageId), (names) => names.filter((n) => n !== name));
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
  return screen.findByRole("heading", { level: 1, name: "hello 2.10-3" });
}

// The names of the distributions that the page lists.
async function findDistributions() {
  const grid = await screen.findByRole("grid", { name: m.packageDistributions() });
  return within(grid)
    .getAllByRole("row")
    .map((row) => row.dataset.rowId);
}

// Unpublishes the package from the distribution of this row, through its context menu, and confirms.
async function unpublishFrom(user: ReturnType<typeof userEvent.setup>, name: string) {
  await findDistributions();
  const row = screen.getAllByRole("row").find((candidate) => candidate.dataset.rowId === name);
  if (row === undefined) {
    throw new Error(`no row for ${name}`);
  }
  await user.pointer({ keys: "[MouseRight]", target: row });
  await user.click(await screen.findByRole("menuitem", { name: m.packageUnpublish() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.packageUnpublishTitle({ count: 1 }),
  });
  expect(within(dialog).getByText(m.packageUnpublishDescription())).toBeInTheDocument();
  await user.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));
}

// Publishes the package into a distribution from the Publish menu.
async function publishInto(user: ReturnType<typeof userEvent.setup>, name: string) {
  await findTitle();
  await user.click(screen.getByRole("button", { name: m.packagePublish() }));
  await user.click(await screen.findByRole("menuitem", { name }));
}

describe("/repositories/$id/packages/$packageId", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [hello];
    distributionNames = ["stable", "testing", "unstable"];
  });

  it("shows the package's fields", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(path);

    await findTitle();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.packageArchitecture(),
      m.packageFilename(),
      m.packageSize(),
      m.packageSha256(),
      m.packageMaintainer(),
      m.packageHomepage(),
      m.packageCreatedBy(),
      m.packageCreatedAt(),
    ]);
    expect(property(m.packageArchitecture())).toHaveTextContent("amd64");
    const download = within(property(m.packageFilename())).getByRole("link", {
      name: m.packageDownload({ filename: "hello_2.10-3_amd64.deb" }),
    });
    expect(download).toHaveAttribute("href", `/api/v1${path}/file`);
    expect(download).toHaveAttribute("download", "hello_2.10-3_amd64.deb");
    expect(property(m.packageSize())).toHaveTextContent("53.2 kB");
    expect(property(m.packageSha256())).toHaveTextContent(sha256);
    expect(
      within(property(m.packageSha256())).getByRole("button", { name: m.packageSha256Copy() }),
    ).toBeInTheDocument();
    expect(property(m.packageMaintainer())).toHaveTextContent("Santiago Vila <sanvila@debian.org>");
    const homepage = within(property(m.packageHomepage())).getByRole("link", {
      name: "https://www.gnu.org/software/hello/",
    });
    expect(homepage).toHaveAttribute("href", "https://www.gnu.org/software/hello/");
    expect(homepage).toHaveAttribute("target", "_blank");
    expect(property(m.packageCreatedBy())).toHaveTextContent(testIdentity.displayName);
    expect(property(m.packageCreatedAt())).toHaveTextContent("3 days ago");

    const description = screen.getByRole("region", { name: m.packageDescription() });
    expect(within(description).getByText(hello.summary ?? "")).toBeInTheDocument();
    expect(
      within(description).getByText(/The GNU hello program produces a familiar/),
    ).toHaveTextContent(hello.description ?? "", { normalizeWhitespace: false });
    expect(await findDistributions()).toEqual(["stable", "testing"]);
    const [stable, testing] = within(
      screen.getByRole("grid", { name: m.packageDistributions() }),
    ).getAllByRole("row");
    expect(stable).toHaveTextContent(testIdentity.displayName);
    expect(stable).toHaveTextContent("2 days ago");
    expect(testing).not.toHaveTextContent(testIdentity.displayName);
    expect(screen.getByRole("button", { name: m.packageActions() })).toBeInTheDocument();
  });

  it("shows the package's dependencies, which it requests once", async () => {
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists());
    server.use(
      http.get(dependenciesPath, ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return HttpResponse.json({
          data: {
            dependencies: [
              { kind: "depends", items: ["libc6 (>= 2.34)", "zlib1g"] },
              { kind: "provides", items: ["greeter"] },
            ],
          },
        });
      }),
    );
    renderRoute(path);

    await findTitle();
    const section = within(screen.getByRole("region", { name: m.packageDependencies() }));
    const depends = await section.findByRole("list", { name: m.packageDependenciesDepends() });
    expect(
      within(depends)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["libc6 (>= 2.34)", "zlib1g"]);
    expect(section.getByRole("list", { name: m.packageDependenciesProvides() })).toHaveTextContent(
      "greeter",
    );
    expect(requested).toEqual([`/api/v1${path}/dependencies`]);
  });

  it("shows the page while the dependencies still load, and when they fail to", async () => {
    let answer = () => {};
    const answered = new Promise<void>((resolve) => {
      answer = resolve;
    });
    server.use(...signedIn(), ...lists());
    server.use(
      http.get(dependenciesPath, async () => {
        await answered;
        return problem(500);
      }),
    );
    renderRoute(path);

    await findTitle();
    const section = within(screen.getByRole("region", { name: m.packageDependencies() }));
    expect(section.getByRole("progressbar", { name: m.loading() })).toBeInTheDocument();

    answer();
    expect(await section.findByRole("alert")).toHaveTextContent(m.packageDependenciesFailed());
    expect(await findDistributions()).toEqual(["stable", "testing"]);
  });

  it("neither shows nor requests the dependencies without package:readDependencies", async () => {
    stored = [
      {
        ...hello,
        allowedActions: hello.allowedActions?.filter(
          (action) => action !== "package:readDependencies",
        ),
      },
    ];
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists());
    server.use(
      http.get(dependenciesPath, ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return problem(403);
      }),
    );
    renderRoute(path);

    await findTitle();
    expect(await findDistributions()).toEqual(["stable", "testing"]);
    expect(screen.queryByRole("region", { name: m.packageDependencies() })).not.toBeInTheDocument();
    expect(requested).toEqual([]);
  });

  it("links the breadcrumbs to the repositories and to the repository", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(path);

    await findTitle();
    const breadcrumbs = within(screen.getByRole("navigation", { name: m.breadcrumbs() }));
    expect(breadcrumbs.getByRole("link", { name: m.repositories() })).toHaveAttribute(
      "href",
      "/repositories",
    );
    expect(breadcrumbs.getByText("hello 2.10-3")).toHaveAttribute("aria-current", "page");
    expect(breadcrumbs.getByRole("link", { name: "internal" })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}`,
    );
  });

  it("shows only what the actor may read, and a homepage that isn't a web address as text", async () => {
    stored = [
      {
        id: hello.id,
        name: "hello",
        homepage: "javascript:alert(1)",
        allowedActions: [],
      },
    ];
    server.use(...signedIn(), ...lists());
    renderRoute(path);

    expect(await screen.findByRole("heading", { level: 1, name: "hello" })).toBeInTheDocument();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.packageHomepage(),
    ]);
    expect(property(m.packageHomepage())).toHaveTextContent("javascript:alert(1)");
    expect(within(property(m.packageHomepage())).queryByRole("link")).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: m.packageDescription() })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: m.packageDistributions() }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: m.packageDependencies() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.packageActions() })).not.toBeInTheDocument();
  });

  it("shows the file without a link, and no actions, to an actor that may only read", async () => {
    stored = [{ ...hello, allowedActions: [] }];
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(path);

    await findTitle();
    expect(property(m.packageFilename())).toHaveTextContent("hello_2.10-3_amd64.deb");
    expect(within(property(m.packageFilename())).queryByRole("link")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.packageActions() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.packagePublish() })).not.toBeInTheDocument();
    const rows = screen.getAllByRole("row");
    // Without unpublish, the rows aren't selectable.
    expect(within(rows[0]).queryByRole("checkbox")).not.toBeInTheDocument();
    await user.pointer({ keys: "[MouseRight]", target: rows[0] });
    expect(screen.queryByRole("menuitem", { name: m.packageUnpublish() })).not.toBeInTheDocument();
  });

  it.each([
    [
      "an unknown package",
      `/repositories/${internal.id}/packages/00000000-0000-4000-8000-000000000542`,
    ],
    [
      "an unknown repository",
      `/repositories/00000000-0000-4000-8000-000000000442/packages/${hello.id}`,
    ],
  ])("shows the page that doesn't exist for %s", async (_, unknown) => {
    server.use(...signedIn(), ...lists());
    renderRoute(unknown);

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("shows the page that doesn't exist without package:read", async () => {
    server.use(...signedIn(), ...lists());
    server.use(permissions(allActions.filter((action) => action !== "package:read")));
    renderRoute(path);

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("publishes into another distribution, says so, and shows it", async () => {
    const published: Array<string> = [];
    server.use(...signedIn(), ...lists(), publishes(published));
    const user = userEvent.setup();
    renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("button", { name: m.packagePublish() }));
    // The menu offers only the distributions that the package isn't in.
    const items = await screen.findAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual(["unstable"]);
    await user.click(items[0]);

    expect(
      await screen.findByText(
        m.packagePublished({ name: "hello 2.10-3", distribution: "unstable" }),
      ),
    ).toBeInTheDocument();
    expect(published).toEqual(["unstable"]);
    await waitFor(async () => {
      expect(await findDistributions()).toEqual(["stable", "testing", "unstable"]);
    });
    // In every distribution, there's nothing left to publish into.
    expect(screen.queryByRole("button", { name: m.packagePublish() })).not.toBeInTheDocument();
  });

  it("says so when the actor may not publish into the distribution", async () => {
    server.use(...signedIn(), ...lists(), publishes([], { unstable: 403 }));
    const user = userEvent.setup();
    renderRoute(path);

    await publishInto(user, "unstable");

    expect(
      await screen.findByText(
        m.packagePublishForbidden({ name: "hello 2.10-3", distribution: "unstable" }),
      ),
    ).toBeInTheDocument();
    expect(await findDistributions()).toEqual(["stable", "testing"]);
  });

  it("says so when the distribution is gone", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.put("/api/v1/repositories/:id/packages/:packageId/distributions/:name", () => {
        distributionNames = ["stable", "testing"];
        return problem(404, "https://pkgsilo/problems/distribution-not-found");
      }),
    );
    const user = userEvent.setup();
    renderRoute(path);

    await publishInto(user, "unstable");

    expect(
      await screen.findByText(m.packagePublishDistributionMissing({ distribution: "unstable" })),
    ).toBeInTheDocument();
    // The distributions load again, so there's nothing left to publish into.
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: m.packagePublish() })).not.toBeInTheDocument();
    });
  });

  it("offers no Publish without package:publish, or where the actor can't read the distributions", async () => {
    stored = [{ ...hello, allowedActions: ["package:unpublish"] }];
    server.use(...signedIn(), ...lists());
    renderRoute(path);

    await findTitle();
    await findDistributions();
    expect(screen.queryByRole("button", { name: m.packagePublish() })).not.toBeInTheDocument();
  });

  it("offers Publish in the empty state of a package in no distribution", async () => {
    stored = [{ ...hello, distributions: [] }];
    const published: Array<string> = [];
    server.use(...signedIn(), ...lists(), publishes(published));
    const user = userEvent.setup();
    renderRoute(path);

    expect(await screen.findByText(m.packageDistributionsEmpty())).toBeInTheDocument();
    await publishInto(user, "stable");

    await waitFor(async () => {
      expect(await findDistributions()).toEqual(["stable"]);
    });
    expect(published).toEqual(["stable"]);
  });

  it("unpublishes from a distribution after a confirmation, says so, and shows it", async () => {
    const unpublished: Array<string> = [];
    server.use(...signedIn(), ...lists(), unpublishes(unpublished));
    const user = userEvent.setup();
    renderRoute(path);

    await unpublishFrom(user, "testing");

    expect(
      await screen.findByText(
        m.packageUnpublished({ name: "hello 2.10-3", distribution: "testing" }),
      ),
    ).toBeInTheDocument();
    expect(unpublished).toEqual(["testing"]);
    await waitFor(async () => {
      expect(await findDistributions()).toEqual(["stable"]);
    });
  });

  it("says so when the actor may not unpublish from the distribution", async () => {
    server.use(...signedIn(), ...lists(), unpublishes([], { stable: 403 }));
    const user = userEvent.setup();
    renderRoute(path);

    await unpublishFrom(user, "stable");

    expect(
      await screen.findByText(m.packageUnpublishForbidden({ name: "hello 2.10-3", count: 1 })),
    ).toBeInTheDocument();
    expect(await findDistributions()).toEqual(["stable", "testing"]);
  });

  it("unpublishes from several distributions and says which failed", async () => {
    const unpublished: Array<string> = [];
    server.use(...signedIn(), ...lists(), unpublishes(unpublished, { testing: 500 }));
    const user = userEvent.setup();
    renderRoute(path);

    await findDistributions();
    for (const row of screen.getAllByRole("row")) {
      await user.click(within(row).getByRole("checkbox"));
    }
    await user.click(screen.getByRole("button", { name: m.packageUnpublish() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packageUnpublishTitle({ count: 2 }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.packageUnpublish() }));

    expect(
      await screen.findByText(
        m.packageUnpublishedPartly({ name: "hello 2.10-3", unpublished: 1, count: 2 }),
      ),
    ).toBeInTheDocument();
    expect(unpublished).toEqual(["stable"]);
    await waitFor(async () => {
      expect(await findDistributions()).toEqual(["testing"]);
    });
  });

  it("deletes the package after a confirmation and goes to the repository's packages", async () => {
    const deleted: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/repositories/:id/packages/:packageId", ({ params }) => {
        deleted.push(String(params.packageId));
        stored = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("button", { name: m.packageActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.packageDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packageDeleteTitle({ name: "hello 2.10-3" }),
    });
    expect(within(dialog).getByText(m.packageDeleteDescription())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.packageDelete() }));

    expect(await screen.findByText(m.packageDeleted({ name: "hello 2.10-3" }))).toBeInTheDocument();
    expect(deleted).toEqual([hello.id]);
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/repositories/${internal.id}`);
    });
    expect(router.state.location.search).toEqual({ tab: "packages" });
    expect(await screen.findByText(m.packagesEmpty())).toBeInTheDocument();
  });

  it("stays on the page when the delete failed", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/repositories/:id/packages/:packageId", () => problem(500)),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(path);

    await findTitle();
    await user.click(screen.getByRole("button", { name: m.packageActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.packageDelete() }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: m.packageDelete() }));

    expect(await screen.findByText(m.packagesDeleteFailed({ count: 1 }))).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(path);
    // The dialog stays open, and the page behind it shows the package again.
    expect(dialog).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(await findTitle()).toBeInTheDocument();
  });
});
