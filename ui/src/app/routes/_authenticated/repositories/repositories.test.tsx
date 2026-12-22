import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const hour = 60 * 60 * 1000;

// Every action on a repository: the actor may do everything to the repositories it can read.
const allowedActions = Object.values(RepositoryResponseAllowedActionsItem);

// internal, a deb repository that the signed-in identity created; el9, an rpm repository; and a
// repository whose name and format the actor can't read, by a creator it can't read either.
const repositories: Array<RepositoryResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000401",
    name: "internal",
    format: "deb",
    description: "Team packages",
    createdBy: testIdentity.id,
    createdAt: new Date(Date.now() - 24 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000402",
    name: "el9",
    format: "rpm",
    description: "",
    createdBy: testIdentity.id,
    createdAt: new Date(Date.now() - 48 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 24 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000403",
    createdBy: "00000000-0000-4000-8000-000000000099",
    allowedActions,
  },
];
const [internal, el9, hidden] = repositories as [
  RepositoryResponse,
  RepositoryResponse,
  RepositoryResponse,
];

// The repositories that the API has: repositories at the start of each test, without the ones
// that deleteRepositories deleted, so that a refetch lists what's left.
let stored: Array<RepositoryResponse> = [];

// The API's lists: the repositories, and the identities that resolve their creators.
function lists() {
  return [
    getListRepositoriesMockHandler(() => ({
      data: stored,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    })),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers a delete with 204, or with 403 for the ids in denied, and records the ids it was asked
// for.
function deleteRepositories(requested: Array<string>, denied: Array<string> = []) {
  return http.delete("/api/v1/repositories/:id", ({ params }) => {
    const id = String(params.id);
    requested.push(id);
    if (denied.includes(id)) {
      return HttpResponse.json(
        { type: "about:blank", title: "Forbidden", status: 403 },
        { status: 403, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    stored = stored.filter((repository) => repository.id !== id);
    return new HttpResponse(null, { status: 204 });
  });
}

async function findRows() {
  const list = await screen.findByRole("grid", { name: m.repositories() });
  return within(list).getAllByRole("row");
}

async function rowIds() {
  return (await findRows()).map((row) => row.getAttribute("data-row-id"));
}

function rowOf(id: string) {
  const row = screen
    .getAllByRole("row")
    .find((candidate) => candidate.getAttribute("data-row-id") === id);
  if (row === undefined) {
    throw new Error(`no row for ${id}`);
  }
  return row;
}

// Selects the rows of these repositories, then presses Delete and confirms the dialog, which says
// that everything in them goes with them.
async function deleteSelected(user: ReturnType<typeof userEvent.setup>, ids: Array<string>) {
  await findRows();
  for (const id of ids) {
    await user.click(within(rowOf(id)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.repositoryDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.repositoriesDeleteTitle({ count: ids.length }),
  });
  expect(within(dialog).getByText(m.repositoriesDeleteDescription())).toBeInTheDocument();
  await user.click(within(dialog).getByRole("button", { name: m.repositoryDelete() }));
}

describe("/repositories", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = repositories;
  });

  it("lists the repositories by name, with the id for a name it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.repositories() }),
    ).toBeInTheDocument();
    // Ordered by the shown name: the id's digits before the letters.
    expect(await rowIds()).toEqual([hidden.id, el9.id, internal.id]);
    expect(screen.getByText(hidden.id)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.repositoryNew() })).toBeInTheDocument();
  });

  it("shows the format, the creator and the last change as chips", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories");

    await findRows();
    const internalRow = rowOf(internal.id);
    expect(within(internalRow).getByText(m.repositoryFormatDeb())).toBeInTheDocument();
    expect(within(internalRow).getByText(testIdentity.displayName)).toBeInTheDocument();
    expect(within(internalRow).getByText("3 hours ago")).toBeInTheDocument();
    expect(within(rowOf(el9.id)).getByText(m.repositoryFormatRpm())).toBeInTheDocument();
    expect(within(rowOf(hidden.id)).getByText(m.identityUnknown())).toBeInTheDocument();
    expect(within(rowOf(hidden.id)).queryByText(m.repositoryFormatDeb())).not.toBeInTheDocument();
  });

  it("links a row to its repository's page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories");

    await findRows();
    expect(within(rowOf(internal.id)).getByRole("link", { name: "internal" })).toHaveAttribute(
      "href",
      `/repositories/${internal.id}`,
    );
  });

  it("marks the menu's Repositories as the current page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories");

    const navigation = await screen.findByRole("navigation", { name: m.mainNavigation() });
    expect(within(navigation).getByRole("link", { name: m.repositories() })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("filters by format and orders by the URL", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories?format=deb,rpm&sort=-name");

    await waitFor(async () => {
      expect(await rowIds()).toEqual([internal.id, el9.id]);
    });
  });

  it("groups a repository whose format it can't read under a name of its own", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories?group=format");

    expect(await screen.findByText(m.repositoryFormatUnknown())).toBeInTheDocument();
    expect(screen.queryByText("undefined")).not.toBeInTheDocument();
  });

  it("says when there are no repositories", async () => {
    stored = [];
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories");

    expect(await screen.findByText(m.repositoriesEmpty())).toBeInTheDocument();
    // The header's button and the empty state's.
    expect(screen.getAllByRole("button", { name: m.repositoryNew() })).toHaveLength(2);
  });

  it("deletes a repository, after saying that everything in it goes too", async () => {
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists(), deleteRepositories(requested));
    const user = userEvent.setup();
    renderRoute("/repositories");

    await deleteSelected(user, [el9.id]);

    expect(await screen.findByText(m.repositoryDeleted({ name: "el9" }))).toBeInTheDocument();
    expect(requested).toEqual([el9.id]);
    expect(await rowIds()).toEqual([hidden.id, internal.id]);
  });

  it("deletes several repositories", async () => {
    server.use(...signedIn(), ...lists(), deleteRepositories([]));
    const user = userEvent.setup();
    renderRoute("/repositories");

    await deleteSelected(user, [internal.id, hidden.id]);

    expect(await screen.findByText(m.repositoriesDeleted({ count: 2 }))).toBeInTheDocument();
    expect(await rowIds()).toEqual([el9.id]);
  });

  it("reports a partly failed delete and keeps the repositories it couldn't delete", async () => {
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists(), deleteRepositories(requested, [hidden.id]));
    const user = userEvent.setup();
    renderRoute("/repositories");

    await deleteSelected(user, [internal.id, hidden.id]);

    expect(
      await screen.findByText(m.repositoriesDeletedPartly({ deleted: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(requested.toSorted()).toEqual([internal.id, hidden.id].toSorted());
    await waitFor(async () => {
      expect(await rowIds()).toEqual([hidden.id, el9.id]);
    });
  });
});

// The list of an actor that may only read, as the mock's reader: no repository allows it anything,
// and the permissions list has only the reads.
describe("/repositories as a reader", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = repositories.map((repository) => ({ ...repository, allowedActions: [] }));
  });

  function signedInAsReader() {
    server.use(...signedIn(), ...lists());
    // After signedIn(), whose permissions it replaces.
    server.use(permissions(["repository:read", "identity:read"]));
  }

  it("doesn't offer to create a repository", async () => {
    signedInAsReader();
    renderRoute("/repositories");

    await findRows();
    expect(screen.queryByRole("button", { name: m.repositoryNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to create the first repository either", async () => {
    stored = [];
    signedInAsReader();
    renderRoute("/repositories");

    expect(await screen.findByText(m.repositoriesEmpty())).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.repositoryNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to delete", async () => {
    signedInAsReader();
    const user = userEvent.setup();
    renderRoute("/repositories");

    await findRows();
    await user.click(within(rowOf(internal.id)).getByRole("checkbox"));
    expect(screen.getByText(m.dataTableSelected({ count: 1 }))).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.repositoryDelete() })).not.toBeInTheDocument();
  });

  it("hides the Repositories entry without repository:read", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions(["identity:read"]));
    renderRoute("/");

    const navigation = await screen.findByRole("navigation", { name: m.mainNavigation() });
    await within(navigation).findByRole("link", { name: m.dashboard() });
    expect(
      within(navigation).queryByRole("link", { name: m.repositories() }),
    ).not.toBeInTheDocument();
  });
});
