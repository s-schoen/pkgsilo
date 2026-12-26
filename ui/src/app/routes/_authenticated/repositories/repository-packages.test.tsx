import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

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
import { routeHref } from "@/utils/route-href.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const day = 24 * 60 * 60 * 1000;

function daysAgo(days: number) {
  return new Date(Date.now() - days * day).toISOString();
}

// internal, whose distributions the actor may read too.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description: "",
  allowedActions: Object.values(RepositoryResponseAllowedActionsItem),
};

// A package that the actor may do everything to.
function pkg(id: string, fields: Omit<PackageResponse, "id">): PackageResponse {
  return {
    id: `00000000-0000-4000-8000-00000000050${id}`,
    createdBy: testIdentity.id,
    allowedActions: Object.values(PackageResponseAllowedActionsItem),
    ...fields,
  };
}

// The packages in the API's order: by name, then the newest version first, then by architecture,
// which no column of the table would give, nor their ids.
const curl = pkg("3", {
  name: "curl",
  version: "8.10.1-1",
  architecture: "amd64",
  summary: "command line tool for transferring data with URL syntax",
  createdAt: daysAgo(2),
});
const helloNew = pkg("2", {
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  summary: "example package based on GNU hello",
  createdAt: daysAgo(5),
});
const helloOld = pkg("1", {
  name: "hello",
  version: "2.9-1",
  architecture: "arm64",
  summary: "example package based on GNU hello",
  createdAt: daysAgo(3),
});

// The packages that the API has: the list handler answers them, the deletes drop from them.
let stored: Array<PackageResponse> = [];

// The names of the repository's distributions that the API has.
let distributionNames: Array<string> = [];

// Answers with a problem of this status and type.
function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Failed", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The API's lists: the repository, the identities, its distributions (distributionNames), and its
// packages, whose requests it records.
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
        data: distributionNames.map((name) => ({ name, createdAt: daysAgo(1) })),
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    http.get("/api/v1/repositories/:id/packages", ({ request }) => {
      requests.push(request.url);
      return HttpResponse.json({
        data: stored,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  ];
}

// Answers a delete with 204, or with a problem of this status for the ids in failing, and records
// the deleted ids.
function deletePackages(deleted: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete("/api/v1/repositories/:id/packages/:packageId", ({ params }) => {
    const id = String(params.packageId);
    const status = failing[id];
    if (status !== undefined) {
      return problem(status);
    }
    deleted.push(id);
    stored = stored.filter((candidate) => candidate.id !== id);
    return new HttpResponse(null, { status: 204 });
  });
}

async function findPackages() {
  const grid = await screen.findByRole("grid", { name: m.packages() });
  return within(grid).getAllByRole("row");
}

// The row of this package: rows share a name when they're versions of one package, so it's found by
// its id.
function rowOf(row: PackageResponse) {
  const found = screen.getAllByRole("row").find((candidate) => candidate.dataset.rowId === row.id);
  if (found === undefined) {
    throw new Error(`no row for ${row.id}`);
  }
  return found;
}

// Selects the rows of these packages, then presses Delete and confirms the dialog.
async function deleteSelected(
  user: ReturnType<typeof userEvent.setup>,
  packages: Array<PackageResponse>,
) {
  await findPackages();
  for (const row of packages) {
    await user.click(within(rowOf(row)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.packageDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.packagesDeleteTitle({ count: packages.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.packageDelete() }));
}

// Opens the publish dialog for this package and chooses the distribution in it.
async function choosePublish(
  user: ReturnType<typeof userEvent.setup>,
  row: PackageResponse,
  distribution: string,
) {
  await findPackages();
  await user.click(within(rowOf(row)).getByRole("checkbox"));
  await user.click(screen.getByRole("button", { name: m.packagesPublishTo() }));
  const dialog = await screen.findByRole("dialog", { name: m.packagesPublishTitle({ count: 1 }) });
  await user.click(publishDistributionSelect(dialog));
  await user.click(await screen.findByRole("option", { name: distribution }));
  return dialog;
}

function publishDistributionSelect(dialog: HTMLElement) {
  return within(dialog).getByRole("button", { name: new RegExp(m.packagesPublishDistribution()) });
}

function rowIds(rows: Array<HTMLElement>) {
  return rows.map((row) => row.dataset.rowId);
}

describe("/repositories/$id's packages", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [curl, helloNew, helloOld];
    distributionNames = [];
  });

  it("lists the packages first, in the API's order, with their properties", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${internal.id}`);

    const tabs = await screen.findAllByRole("tab");
    expect(tabs.map((tab) => tab.textContent)).toEqual([m.packages(), m.repositoryDistributions()]);
    expect(tabs[0]).toHaveAttribute("aria-selected", "true");
    expect(rowIds(await findPackages())).toEqual([curl.id, helloNew.id, helloOld.id]);
    const row = within(rowOf(helloOld));
    expect(row.getByText("hello")).toBeInTheDocument();
    expect(row.getByText("example package based on GNU hello")).toBeInTheDocument();
    expect(row.getByText("2.9-1")).toBeInTheDocument();
    expect(row.getByText("arm64")).toBeInTheDocument();
    expect(row.getByText("3 days ago")).toBeInTheDocument();
    expect(row.getByRole("link", { name: /^hello/ })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}/packages/${helloOld.id}`,
    );
  });

  it("filters the packages by name", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    await user.type(screen.getByRole("searchbox", { name: m.dataTableSearch() }), "hel");
    await waitFor(async () => {
      expect(rowIds(await findPackages())).toEqual([helloNew.id, helloOld.id]);
    });

    // The search matches the name, not the summary or the version.
    await user.clear(screen.getByRole("searchbox", { name: m.dataTableSearch() }));
    await user.type(screen.getByRole("searchbox", { name: m.dataTableSearch() }), "2.9");
    expect(await screen.findByText(m.dataTableNoMatches())).toBeInTheDocument();
  });

  it("shows the empty state", async () => {
    stored = [];
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByText(m.packagesEmpty())).toBeInTheDocument();
  });

  it("shows the packages without Delete to an actor that may only download them", async () => {
    stored = [curl, helloNew].map((row) => ({ ...row, allowedActions: ["package:download"] }));
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    // Without deletes, the rows aren't selectable.
    expect(within(rowOf(curl)).queryByRole("checkbox")).not.toBeInTheDocument();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(curl) });
    expect(screen.queryByRole("menuitem", { name: m.packageDelete() })).not.toBeInTheDocument();
  });

  it("offers Delete only on the packages that the actor may delete", async () => {
    stored = [curl, { ...helloNew, allowedActions: ["package:download"] }];
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(helloNew) });
    expect(screen.queryByRole("menuitem", { name: m.packageDelete() })).not.toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.pointer({ keys: "[MouseRight]", target: rowOf(curl) });
    expect(await screen.findByRole("menuitem", { name: m.packageDelete() })).toBeInTheDocument();
  });

  it("publishes the selected packages into a distribution, and keeps them selected", async () => {
    distributionNames = ["bookworm", "trixie"];
    const changes: Array<unknown> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.post("/api/v1/repositories/:id/packages/publications", async ({ request }) => {
        changes.push(await request.json());
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    for (const row of [curl, helloNew]) {
      await user.click(within(rowOf(row)).getByRole("checkbox"));
    }
    await user.click(screen.getByRole("button", { name: m.packagesPublishTo() }));
    const dialog = await screen.findByRole("dialog", {
      name: m.packagesPublishTitle({ count: 2 }),
    });
    await user.click(
      within(dialog).getByRole("button", { name: new RegExp(m.packagesPublishDistribution()) }),
    );
    await user.click(await screen.findByRole("option", { name: "trixie" }));
    await user.click(within(dialog).getByRole("button", { name: m.packagePublish() }));

    expect(
      await screen.findByText(m.packagesPublished({ count: 2, distribution: "trixie" })),
    ).toBeInTheDocument();
    expect(changes).toEqual([{ distribution: "trixie", publish: [curl.id, helloNew.id] }]);
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(screen.getByText(m.dataTableSelected({ count: 2 }))).toBeInTheDocument();
  });

  it("loads the packages again after a publish", async () => {
    distributionNames = ["trixie"];
    const requests: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(requests),
      http.post(
        "/api/v1/repositories/:id/packages/publications",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await choosePublish(user, curl, "trixie");
    const loads = requests.length;
    await user.click(within(dialog).getByRole("button", { name: m.packagePublish() }));

    await waitFor(() => {
      expect(requests.length).toBeGreaterThan(loads);
    });
  });

  it("no longer lists a version that the publish removed", async () => {
    distributionNames = ["trixie"];
    server.use(
      ...signedIn(),
      ...lists(),
      http.post("/api/v1/repositories/:id/packages/publications", () => {
        stored = stored.filter(({ id }) => id !== helloOld.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await choosePublish(user, helloNew, "trixie");
    await user.click(within(dialog).getByRole("button", { name: m.packagePublish() }));

    await waitFor(() => {
      expect(
        screen.queryAllByRole("row", { hidden: true }).map((row) => row.dataset.rowId),
      ).not.toContain(helloOld.id);
    });
    expect(rowOf(helloNew)).toBeInTheDocument();
  });

  it("no longer offers a distribution to publish into that's gone", async () => {
    distributionNames = ["bookworm", "trixie"];
    server.use(
      ...signedIn(),
      ...lists(),
      http.post("/api/v1/repositories/:id/packages/publications", () =>
        problem(404, "https://pkgsilo/problems/distribution-not-found"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await choosePublish(user, curl, "trixie");
    distributionNames = ["bookworm"];
    await user.click(within(dialog).getByRole("button", { name: m.packagePublish() }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.packagePublishDistributionMissing({ distribution: "trixie" }),
    );
    await user.click(publishDistributionSelect(dialog));
    await waitFor(() => {
      expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual([
        "bookworm",
      ]);
    });
  });

  it.each([
    ["without a distribution to publish into", [], internal.allowedActions],
    [
      "where the actor can't read the distributions",
      ["trixie"],
      internal.allowedActions?.filter((action) => action !== "repository:readDistributions"),
    ],
  ])("doesn't offer to publish %s", async (_, names, allowedActions) => {
    distributionNames = names;
    // MSW takes the first handler of one server.use, so the repositories go before lists()'s.
    server.use(
      ...signedIn(),
      getListRepositoriesMockHandler({
        data: [{ ...internal, allowedActions }],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      ...lists(),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    await user.click(within(rowOf(curl)).getByRole("checkbox"));
    expect(screen.getByRole("button", { name: m.packageDelete() })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.packagesPublishTo() })).not.toBeInTheDocument();
  });

  it("hides the tab without package:read, and doesn't load the packages", async () => {
    const requests: Array<string> = [];
    server.use(
      permissions(allActions.filter((action) => action !== "package:read")),
      ...signedIn(),
      ...lists(requests),
    );
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByRole("tab", { name: m.repositoryDistributions() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByRole("tab", { name: m.packages() })).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("selects the tab that the URL names", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${internal.id}?tab=distributions`);

    expect(await screen.findByRole("tab", { name: m.repositoryDistributions() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  describe("the filter for unpublished packages", () => {
    const filtered = routeHref(
      "/repositories/$id",
      { id: internal.id },
      { tab: "packages", publication: "unpublished" },
    );

    beforeEach(() => {
      // helloOld's distributions are hidden, so it doesn't count as unpublished.
      stored = [
        { ...curl, distributions: ["bookworm"] },
        { ...helloNew, distributions: [] },
        helloOld,
      ];
      server.use(...signedIn(), ...lists());
    });

    it("is on when a link or a reload opens its URL", async () => {
      renderRoute(filtered);

      expect(rowIds(await findPackages())).toEqual([helloNew.id]);
      expect(
        screen.getByRole("button", { name: m.dataTableFiltersCount({ count: 1 }) }),
      ).toBeInTheDocument();
    });

    it("goes into the URL next to the tab, and out of it", async () => {
      const user = userEvent.setup();
      const { router } = renderRoute(`/repositories/${internal.id}?tab=packages`);

      expect(await findPackages()).toHaveLength(3);
      await user.click(screen.getByRole("button", { name: m.dataTableFilters() }));
      await user.click(await screen.findByRole("option", { name: m.packageUnpublishedFilter() }));
      await waitFor(() => {
        expect(router.state.location.search).toEqual({
          tab: "packages",
          publication: "unpublished",
        });
      });
      await user.keyboard("{Escape}");
      expect(rowIds(await findPackages())).toEqual([helloNew.id]);

      const chips = screen.getByRole("grid", { name: m.dataTableActiveFilters() });
      await user.click(within(chips).getByRole("button"));
      await waitFor(() => {
        expect(router.state.location.search).toEqual({ tab: "packages" });
      });
      expect(await findPackages()).toHaveLength(3);
    });

    it("leaves the distributions alone, and stays on when the user switches tabs", async () => {
      distributionNames = ["bookworm", "trixie"];
      const user = userEvent.setup();
      renderRoute(filtered);

      await findPackages();
      await user.click(screen.getByRole("tab", { name: m.repositoryDistributions() }));
      const grid = await screen.findByRole("grid", { name: m.repositoryDistributions() });
      expect(within(grid).getAllByRole("row")).toHaveLength(2);

      await user.click(screen.getByRole("tab", { name: m.packages() }));
      expect(rowIds(await findPackages())).toEqual([helloNew.id]);
    });

    it("drops a malformed value", async () => {
      const { router } = renderRoute(`/repositories/${internal.id}?tab=packages&publication=other`);

      expect(await findPackages()).toHaveLength(3);
      expect(router.state.matches.at(-1)?.search).toEqual({ tab: "packages" });
    });

    it("hides, and filters nothing, without distributions to read", async () => {
      stored = [curl, helloNew, helloOld];
      renderRoute(filtered);

      expect(await findPackages()).toHaveLength(3);
      expect(screen.queryByRole("button", { name: m.dataTableFilters() })).not.toBeInTheDocument();
    });

    it("says that no package matches, instead of that there are none", async () => {
      stored = [{ ...curl, distributions: ["bookworm"] }];
      renderRoute(filtered);

      expect(await screen.findByText(m.dataTableNoMatches())).toBeInTheDocument();
      expect(screen.queryByText(m.packagesEmpty())).not.toBeInTheDocument();
    });
  });

  it("deletes a package after a confirmation, says so, and loads the list again", async () => {
    const requests: Array<string> = [];
    const deleted: Array<string> = [];
    server.use(...signedIn(), ...lists(requests), deletePackages(deleted));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    const loads = requests.length;
    await user.pointer({ keys: "[MouseRight]", target: rowOf(helloOld) });
    await user.click(await screen.findByRole("menuitem", { name: m.packageDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.packagesDeleteTitle({ count: 1 }),
    });
    expect(within(dialog).getByText(m.packagesDeleteDescription())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.packageDelete() }));

    expect(await screen.findByText(m.packageDeleted({ name: "hello 2.9-1" }))).toBeInTheDocument();
    expect(deleted).toEqual([helloOld.id]);
    await waitFor(async () => {
      expect(rowIds(await findPackages())).toEqual([curl.id, helloNew.id]);
    });
    await waitFor(() => {
      expect(requests.length).toBeGreaterThan(loads);
    });
  });

  it("deletes several packages and keeps the one whose delete failed", async () => {
    const deleted: Array<string> = [];
    server.use(...signedIn(), ...lists(), deletePackages(deleted, { [helloOld.id]: 500 }));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, [helloNew, helloOld]);

    expect(
      await screen.findByText(m.packagesDeletedPartly({ deleted: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(deleted).toEqual([helloNew.id]);
    await waitFor(async () => {
      expect(rowIds(await findPackages())).toEqual([curl.id, helloOld.id]);
    });
  });

  it("says so when every delete failed", async () => {
    server.use(...signedIn(), ...lists(), deletePackages([], { [curl.id]: 500 }));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, [curl]);

    expect(await screen.findByText(m.packagesDeleteFailed({ count: 1 }))).toBeInTheDocument();
    expect(rowIds(await findPackages())).toEqual([curl.id, helloNew.id, helloOld.id]);
  });

  it("says so when the actor may not delete the package", async () => {
    server.use(...signedIn(), ...lists(), deletePackages([], { [curl.id]: 403 }));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, [curl]);

    expect(await screen.findByText(m.packagesDeleteForbidden({ count: 1 }))).toBeInTheDocument();
  });

  it("takes a package that's gone already as deleted", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/repositories/:id/packages/:packageId", () =>
        problem(404, "https://pkgsilo/problems/package-not-found"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, [curl]);

    expect(
      await screen.findByText(m.packageDeleted({ name: "curl 8.10.1-1" })),
    ).toBeInTheDocument();
  });
});

// An upload that the API received.
type Upload = { contentType: string | null; distributions: Array<string>; body: string };

// Answers an upload by storing the package and answering 201 with it, or with response, and records
// the upload.
function uploadPackage(uploads: Array<Upload>, response?: () => Response) {
  return http.post("/api/v1/repositories/:id/packages", async ({ request }) => {
    uploads.push({
      contentType: request.headers.get("Content-Type"),
      distributions: new URL(request.url).searchParams.getAll("distribution"),
      body: await request.text(),
    });
    if (response !== undefined) {
      return response();
    }
    const uploaded = pkg("4", {
      name: "zlib",
      version: "1.3-1",
      architecture: "amd64",
      createdAt: new Date().toISOString(),
    });
    stored = [...stored, uploaded];
    return HttpResponse.json({ data: uploaded }, { status: 201 });
  });
}

const debFile = new File(["!<arch>\n"], "zlib_1.3-1_amd64.deb");

// Opens the upload dialog from the toolbar and chooses the file.
async function openUpload(user: ReturnType<typeof userEvent.setup>) {
  await findPackages();
  await user.click(screen.getByRole("button", { name: m.packageUpload() }));
  const dialog = await screen.findByRole("dialog", { name: m.packageUpload() });
  await user.upload(
    within(dialog).getByLabelText(m.packageUploadFile(), { selector: "input" }),
    debFile,
  );
  return dialog;
}

describe("/repositories/$id's package upload", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [curl, helloNew, helloOld];
    distributionNames = ["stable", "testing"];
  });

  it("uploads the file into the distributions checked, says so, and lists the package", async () => {
    const uploads: Array<Upload> = [];
    server.use(...signedIn(), ...lists(), uploadPackage(uploads));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await openUpload(user);
    expect(
      within(dialog).getByLabelText(m.packageUploadFile(), { selector: "input" }),
    ).toHaveAttribute("accept", ".deb");
    await user.click(await within(dialog).findByRole("checkbox", { name: "testing" }));
    await user.click(within(dialog).getByRole("button", { name: m.packageUploadSubmit() }));

    expect(await screen.findByText(m.packageUploaded({ name: "zlib 1.3-1" }))).toBeInTheDocument();
    expect(uploads).toEqual([
      { contentType: "application/octet-stream", distributions: ["testing"], body: "!<arch>\n" },
    ]);
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: m.packageUpload() })).not.toBeInTheDocument();
    });
    await waitFor(async () => {
      expect(rowIds(await findPackages())).toContain(stored[3].id);
    });
  });

  it("offers the upload in the empty state", async () => {
    stored = [];
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByText(m.packagesEmpty())).toBeInTheDocument();
    const buttons = screen.getAllByRole("button", { name: m.packageUpload() });
    await user.click(buttons[buttons.length - 1]);

    expect(await screen.findByRole("dialog", { name: m.packageUpload() })).toBeInTheDocument();
  });

  it("hides Upload without package:create", async () => {
    server.use(
      permissions(allActions.filter((action) => action !== "package:create")),
      ...signedIn(),
      ...lists(),
    );
    renderRoute(`/repositories/${internal.id}`);

    await findPackages();
    expect(screen.queryByRole("button", { name: m.packageUpload() })).not.toBeInTheDocument();
  });

  it("offers no distributions to an actor that may not read them", async () => {
    const uploads: Array<Upload> = [];
    server.use(...signedIn(), ...lists(), uploadPackage(uploads));
    // The handlers of a later use come first.
    server.use(
      getListRepositoriesMockHandler({
        data: [
          {
            ...internal,
            allowedActions: internal.allowedActions?.filter(
              (action) => action !== "repository:readDistributions",
            ),
          },
        ],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await openUpload(user);
    expect(
      within(dialog).queryByRole("group", { name: m.packageUploadDistributions() }),
    ).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.packageUploadSubmit() }));

    expect(await screen.findByText(m.packageUploaded({ name: "zlib 1.3-1" }))).toBeInTheDocument();
    expect(uploads.map((upload) => upload.distributions)).toEqual([[]]);
  });

  it("shows why the API rejects the file, and keeps the dialog", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      uploadPackage([], () =>
        HttpResponse.json(
          {
            type: "https://pkgsilo/problems/invalid-package",
            title: "Invalid package",
            status: 422,
            detail: "not an ar archive",
          },
          { status: 422, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await openUpload(user);
    await user.click(within(dialog).getByRole("button", { name: m.packageUploadSubmit() }));

    expect(
      await within(dialog).findByText(m.packageUploadInvalid({ reason: "not an ar archive" })),
    ).toBeInTheDocument();
    expect(screen.getByRole("dialog", { name: m.packageUpload() })).toBeInTheDocument();
  });

  it("loads the distributions again when a checked one is gone", async () => {
    let distributionLoads = 0;
    server.use(
      ...signedIn(),
      ...lists(),
      uploadPackage([], () => problem(404, "https://pkgsilo/problems/distribution-not-found")),
    );
    // The handlers of a later use come first.
    server.use(
      http.get("/api/v1/repositories/:id/distributions", () => {
        distributionLoads += 1;
        return HttpResponse.json({
          data: distributionNames.map((name) => ({ name, createdAt: daysAgo(1) })),
          pagination: { offset: 0, limit: 100, nextOffset: null },
        });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await openUpload(user);
    await user.click(await within(dialog).findByRole("checkbox", { name: "stable" }));
    const loads = distributionLoads;
    distributionNames = ["testing"];
    await user.click(within(dialog).getByRole("button", { name: m.packageUploadSubmit() }));

    expect(
      await within(dialog).findByText(m.packageUploadDistributionMissing()),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(distributionLoads).toBeGreaterThan(loads);
    });
    await waitFor(() => {
      expect(within(dialog).queryByRole("checkbox", { name: "stable" })).not.toBeInTheDocument();
    });
  });

  it("says so in the dialog when the actor may not upload the package", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      uploadPackage([], () => problem(403)),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    const dialog = await openUpload(user);
    await user.click(within(dialog).getByRole("button", { name: m.packageUploadSubmit() }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(m.packageUploadForbidden());
  });
});
