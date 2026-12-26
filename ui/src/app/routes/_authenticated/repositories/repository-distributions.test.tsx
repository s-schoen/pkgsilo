import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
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
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const day = 24 * 60 * 60 * 1000;

function daysAgo(days: number) {
  return new Date(Date.now() - days * day).toISOString();
}

// internal, whose distributions the actor may read, create and delete.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description: "",
  allowedActions: Object.values(RepositoryResponseAllowedActionsItem),
};

// The distributions in the order they were created, by the signed-in identity.
const bookworm: DistributionResponse = {
  name: "bookworm",
  createdBy: testIdentity.id,
  createdAt: daysAgo(10),
};
const trixie: DistributionResponse = {
  name: "trixie",
  createdBy: testIdentity.id,
  createdAt: daysAgo(2),
};
const sid: DistributionResponse = {
  name: "sid",
  createdBy: testIdentity.id,
  createdAt: daysAgo(1),
};

// The distributions that the API has: the list handler answers them, the deletes drop from them.
let stored: Array<DistributionResponse> = [];

// The handlers of a browser that is signed in as an identity that may do everything but read
// packages, so that the distributions tab is the page's only one. MSW takes the first handler of
// one server.use, so the permissions go before signedIn()'s.
function signedInWithoutPackages() {
  return [
    permissions(allActions.filter((action) => !action.startsWith("package:"))),
    ...signedIn(),
  ];
}

// Answers with a problem of this status and type.
function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Failed", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The API's lists: the repository, the identities, and the repository's distributions, whose
// requests it records.
function lists(repository: RepositoryResponse, requests: Array<string> = []) {
  return [
    getListRepositoriesMockHandler({
      data: [repository],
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
    http.get("/api/v1/repositories/:id/distributions", ({ request }) => {
      requests.push(request.url);
      return HttpResponse.json({
        data: stored,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  ];
}

// Answers a delete with 204, or with a problem of this status for the names in failing, and records
// the deleted names.
function deleteDistributions(
  deleted: Array<string>,
  failing: Partial<Record<string, number>> = {},
) {
  return http.delete("/api/v1/repositories/:id/distributions/:name", ({ params }) => {
    const name = String(params.name);
    const status = failing[name];
    if (status !== undefined) {
      return problem(status);
    }
    deleted.push(name);
    stored = stored.filter((distribution) => distribution.name !== name);
    return new HttpResponse(null, { status: 204 });
  });
}

// Answers a create with 201, or with a problem of this status and type, and records the created
// names, which the list handler then answers too.
function createDistributions(created: Array<string>, failure?: { status: number; type?: string }) {
  return http.post("/api/v1/repositories/:id/distributions", async ({ request }) => {
    if (failure !== undefined) {
      return problem(failure.status, failure.type);
    }
    const { name } = (await request.json()) as { name: string };
    created.push(name);
    const distribution = {
      name,
      createdBy: testIdentity.id,
      createdAt: new Date().toISOString(),
    };
    stored = [...stored, distribution];
    return HttpResponse.json({ data: distribution }, { status: 201 });
  });
}

async function findDistributions() {
  const grid = await screen.findByRole("grid", { name: m.repositoryDistributions() });
  return within(grid).getAllByRole("row");
}

function rowOf(name: string) {
  return screen.getByRole("row", { name });
}

// Opens the create dialog, from the toolbar or the empty state, and types the name.
async function typeName(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(await screen.findByRole("button", { name: m.repositoryDistributionNew() }));
  const dialog = await screen.findByRole("dialog", { name: m.repositoryDistributionNew() });
  await user.type(
    within(dialog).getByRole("textbox", { name: m.repositoryDistributionName() }),
    name,
  );
  return dialog;
}

// Selects the rows of these distributions, then presses Delete and confirms the dialog.
async function deleteSelected(user: ReturnType<typeof userEvent.setup>, names: Array<string>) {
  await findDistributions();
  for (const name of names) {
    await user.click(within(rowOf(name)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.repositoryDistributionDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.repositoryDistributionsDeleteTitle({ count: names.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.repositoryDistributionDelete() }));
}

describe("/repositories/$id's distributions", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [bookworm, trixie, sid];
  });

  it("lists the distributions in the order created, with their properties", async () => {
    // In another order than created: the tab orders them itself.
    stored = [sid, bookworm, trixie];
    server.use(...signedInWithoutPackages(), ...lists(internal));
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByRole("tab", { name: m.repositoryDistributions() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const rows = await findDistributions();
    expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual([
      "bookworm",
      "trixie",
      "sid",
    ]);
    const trixieRow = within(rowOf("trixie"));
    expect(trixieRow.getByText(testIdentity.displayName)).toBeInTheDocument();
    expect(trixieRow.getByText("2 days ago")).toBeInTheDocument();
    expect(trixieRow.getByRole("link", { name: "trixie" })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}/distributions/trixie`,
    );
    expect(screen.getByRole("button", { name: m.repositoryDistributionNew() })).toBeInTheDocument();
  });

  it("shows the empty state, with New distribution where the actor may create one", async () => {
    stored = [];
    server.use(...signedInWithoutPackages(), ...lists(internal));
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByText(m.repositoryDistributionsEmpty())).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.repositoryDistributionNew() })).toBeInTheDocument();
  });

  it("shows a reader the distributions without New distribution or Delete", async () => {
    server.use(
      ...signedInWithoutPackages(),
      ...lists({ ...internal, allowedActions: ["repository:readDistributions"] }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    expect(
      screen.queryByRole("button", { name: m.repositoryDistributionNew() }),
    ).not.toBeInTheDocument();
    // Without deletes, the rows aren't selectable.
    expect(within(rowOf("trixie")).queryByRole("checkbox")).not.toBeInTheDocument();
    await user.pointer({ keys: "[MouseRight]", target: rowOf("trixie") });
    expect(
      screen.queryByRole("menuitem", { name: m.repositoryDistributionDelete() }),
    ).not.toBeInTheDocument();
  });

  it("shows an actor that may only create distributions the tab, without loading the list", async () => {
    const requests: Array<string> = [];
    server.use(
      ...signedInWithoutPackages(),
      ...lists({ ...internal, allowedActions: ["repository:createDistribution"] }, requests),
    );
    renderRoute(`/repositories/${internal.id}`);

    expect(
      await screen.findByRole("tab", { name: m.repositoryDistributions() }),
    ).toBeInTheDocument();
    expect(screen.getByText(m.repositoryDistributionsHidden())).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.repositoryDistributionNew() })).toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it.each([
    { name: "without the limit", update: [], isShown: false },
    {
      name: "with the limit",
      update: ["repository:updateDistribution"] as const,
      isShown: true,
    },
  ])(
    "offers a new distribution $name, as the actor may update them",
    async ({ update, isShown }) => {
      server.use(
        ...signedInWithoutPackages(),
        ...lists({ ...internal, allowedActions: ["repository:createDistribution", ...update] }),
      );
      const user = userEvent.setup();
      renderRoute(`/repositories/${internal.id}`);

      await user.click(await screen.findByRole("button", { name: m.repositoryDistributionNew() }));

      const dialog = await screen.findByRole("dialog", { name: m.repositoryDistributionNew() });
      expect(
        within(dialog).queryAllByRole("textbox", { name: m.repositoryDistributionMaxVersions() }),
      ).toHaveLength(isShown ? 1 : 0);
    },
  );

  it("hides the tab bar without a visible tab, and doesn't load the distributions", async () => {
    const requests: Array<string> = [];
    server.use(
      ...signedInWithoutPackages(),
      ...lists({ ...internal, allowedActions: [] }, requests),
    );
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("selects the distributions tab for a tab in the URL that isn't there", async () => {
    server.use(...signedInWithoutPackages(), ...lists(internal));
    const { router } = renderRoute(`/repositories/${internal.id}?tab=releases`);

    expect(await screen.findByRole("tab", { name: m.repositoryDistributions() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(router.state.location.search).toEqual({});
  });

  it("deletes a distribution after a confirmation, and says so", async () => {
    const deleted: Array<string> = [];
    server.use(...signedInWithoutPackages(), ...lists(internal), deleteDistributions(deleted));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    await user.pointer({ keys: "[MouseRight]", target: rowOf("trixie") });
    await user.click(
      await screen.findByRole("menuitem", { name: m.repositoryDistributionDelete() }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: m.repositoryDistributionsDeleteTitle({ count: 1 }),
    });
    expect(
      within(dialog).getByText(m.repositoryDistributionsDeleteDescription()),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionDelete() }),
    );

    expect(
      await screen.findByText(m.repositoryDistributionDeleted({ name: "trixie" })),
    ).toBeInTheDocument();
    expect(deleted).toEqual(["trixie"]);
    await waitFor(() => {
      expect(screen.queryByRole("row", { name: "trixie" })).not.toBeInTheDocument();
    });
  });

  it("deletes several distributions and keeps the one whose delete failed", async () => {
    const deleted: Array<string> = [];
    server.use(
      ...signedInWithoutPackages(),
      ...lists(internal),
      deleteDistributions(deleted, { sid: 500 }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, ["trixie", "sid"]);

    expect(
      await screen.findByText(m.repositoryDistributionsDeletedPartly({ deleted: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(deleted).toEqual(["trixie"]);
    await waitFor(async () => {
      const rows = await findDistributions();
      expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["bookworm", "sid"]);
    });
  });

  it("says so when the actor may not delete the distribution", async () => {
    server.use(
      ...signedInWithoutPackages(),
      ...lists(internal),
      deleteDistributions([], { trixie: 403 }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await deleteSelected(user, ["trixie"]);

    expect(
      await screen.findByText(m.repositoryDistributionsDeleteForbidden({ count: 1 })),
    ).toBeInTheDocument();
  });

  it("creates a distribution, says so, and lists it", async () => {
    stored = [bookworm];
    const created: Array<string> = [];
    server.use(...signedInWithoutPackages(), ...lists(internal), createDistributions(created));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    const dialog = await typeName(user, "trixie");
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionCreate() }),
    );

    expect(
      await screen.findByText(m.repositoryDistributionCreated({ name: "trixie" })),
    ).toBeInTheDocument();
    expect(created).toEqual(["trixie"]);
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: m.repositoryDistributionNew() }),
      ).not.toBeInTheDocument();
    });
    expect(await screen.findByRole("row", { name: "trixie" })).toBeInTheDocument();
  });

  it("creates the first distribution from the empty state", async () => {
    stored = [];
    const created: Array<string> = [];
    server.use(...signedInWithoutPackages(), ...lists(internal), createDistributions(created));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByText(m.repositoryDistributionsEmpty())).toBeInTheDocument();
    const dialog = await typeName(user, "bookworm");
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionCreate() }),
    );

    expect(await screen.findByRole("row", { name: "bookworm" })).toBeInTheDocument();
    expect(created).toEqual(["bookworm"]);
  });

  it("checks the name before sending it", async () => {
    const created: Array<string> = [];
    server.use(...signedInWithoutPackages(), ...lists(internal), createDistributions(created));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    const dialog = await typeName(user, "Sid");
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionCreate() }),
    );

    const input = within(dialog).getByRole("textbox", { name: m.repositoryDistributionName() });
    await waitFor(() => {
      expect(input).toHaveAccessibleDescription(
        expect.stringContaining(m.repositoryDistributionNameInvalid()),
      );
    });
    expect(created).toEqual([]);
  });

  it("shows a taken name on the field, and keeps the dialog", async () => {
    server.use(
      ...signedInWithoutPackages(),
      ...lists(internal),
      createDistributions([], {
        status: 409,
        type: "https://pkgsilo/problems/distribution-name-taken",
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    const dialog = await typeName(user, "unstable");
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionCreate() }),
    );

    const input = within(dialog).getByRole("textbox", { name: m.repositoryDistributionName() });
    await waitFor(() => {
      expect(input).toHaveAccessibleDescription(
        expect.stringContaining(m.repositoryDistributionNameTaken()),
      );
    });
    expect(input).toHaveValue("unstable");
  });

  it("says so when the actor may not create the distribution, and keeps the dialog", async () => {
    server.use(
      ...signedInWithoutPackages(),
      ...lists(internal),
      createDistributions([], { status: 403 }),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await findDistributions();
    const dialog = await typeName(user, "unstable");
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryDistributionCreate() }),
    );

    expect(await screen.findByText(m.repositoryDistributionCreateForbidden())).toBeInTheDocument();
    expect(
      within(dialog).getByRole("textbox", { name: m.repositoryDistributionName() }),
    ).toHaveValue("unstable");
  });
});
