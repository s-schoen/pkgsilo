import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import { toastQueue } from "@/components/ui/toast";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

const hour = 60 * 60 * 1000;

// Every action on a group: the actor may do everything to the groups it can read.
const allowedActions = Object.values(GroupResponseAllowedActionsItem);

// builders, which the signed-in identity created; admins, which pkgsilo created; and a group whose
// name the actor can't read, by a creator it can't read either.
const groups: Array<GroupResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000101",
    name: "builders",
    createdBy: testIdentity.id,
    createdAt: new Date(Date.now() - 24 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000102",
    name: "admins",
    createdBy: PKGSILO_ID,
    createdAt: new Date(Date.now() - 48 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 24 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000103",
    createdBy: "00000000-0000-4000-8000-000000000099",
    allowedActions,
  },
];
const [builders, admins, hidden] = groups as [GroupResponse, GroupResponse, GroupResponse];

// The groups that the API has: groups at the start of each test, without the ones that
// deleteGroups deleted, so that a refetch, as after a denied delete, lists what's left.
let stored: Array<GroupResponse> = [];

// The API's lists: the groups, and the identities that resolve their creators.
function lists() {
  return [
    getListGroupsMockHandler(() => ({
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
function deleteGroups(requested: Array<string>, denied: Array<string> = []) {
  return http.delete("/api/v1/groups/:id", ({ params }) => {
    const id = String(params.id);
    requested.push(id);
    if (denied.includes(id)) {
      return HttpResponse.json(
        { type: "about:blank", title: "Forbidden", status: 403 },
        { status: 403, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    stored = stored.filter((group) => group.id !== id);
    return new HttpResponse(null, { status: 204 });
  });
}

async function findRows() {
  const list = await screen.findByRole("grid", { name: m.groups() });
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

// Selects the rows of these groups, then presses Delete and confirms the dialog.
async function deleteSelected(user: ReturnType<typeof userEvent.setup>, ids: Array<string>) {
  await findRows();
  for (const id of ids) {
    await user.click(within(rowOf(id)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.dataTableDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.dataTableDeleteTitle({ count: ids.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));
}

describe("/groups", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = groups;
  });

  it("lists the groups by name, with the id for a name it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups");

    expect(await screen.findByRole("heading", { level: 1, name: m.groups() })).toBeInTheDocument();
    // Ordered by the shown name: the id's digits before the letters.
    expect(await rowIds()).toEqual([hidden.id, admins.id, builders.id]);
    expect(screen.getByText(hidden.id)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.groupNew() })).toBeInTheDocument();
  });

  it("shows the creator and the last change as chips", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups");

    const [hiddenRow, adminsRow, buildersRow] = (await findRows()) as [
      HTMLElement,
      HTMLElement,
      HTMLElement,
    ];
    expect(within(buildersRow).getByText(testIdentity.displayName)).toBeInTheDocument();
    expect(within(buildersRow).getByText("3 hours ago")).toBeInTheDocument();
    expect(within(adminsRow).getByText("pkgsilo")).toBeInTheDocument();
    expect(within(adminsRow).getByText("yesterday")).toBeInTheDocument();
    expect(within(hiddenRow).getByText(m.identityUnknown())).toBeInTheDocument();
  });

  it("links a row to its group's page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups");

    await findRows();
    expect(within(rowOf(admins.id)).getByRole("link", { name: "admins" })).toHaveAttribute(
      "href",
      `/groups/${admins.id}`,
    );
  });

  it("marks the menu's Groups as the current page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups");

    const section = await screen.findByRole("list", { name: m.administration() });
    expect(within(section).getByRole("link", { name: m.groups() })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("filters by creator and orders by the URL", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/groups?createdBy=${testIdentity.id},${PKGSILO_ID}&sort=-name`);

    await waitFor(async () => {
      expect(await rowIds()).toEqual([builders.id, admins.id]);
    });
  });

  it("groups by creator from the URL", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups?group=createdBy");

    const tree = await screen.findByRole("treegrid", { name: m.groups() });
    const groupRows = () =>
      within(tree)
        .getAllByRole("row")
        .filter((row) => !row.hasAttribute("data-row-id"));
    await waitFor(() => {
      expect(groupRows()).toHaveLength(3);
    });
    const [adaGroup, pkgsiloGroup, unknownGroup] = groupRows();
    expect(adaGroup).toHaveTextContent(testIdentity.displayName);
    expect(pkgsiloGroup).toHaveTextContent("pkgsilo");
    expect(unknownGroup).toHaveTextContent(m.identityUnknown());
  });

  it("offers to create the first group", async () => {
    stored = [];
    server.use(...signedIn(), ...lists());
    renderRoute("/groups");

    expect(await screen.findByText(m.groupsEmpty())).toBeInTheDocument();
    // The header's and the empty state's.
    expect(screen.getAllByRole("button", { name: m.groupNew() })).toHaveLength(2);
  });

  it("deletes a group, says so in a toast, and reloads the permissions", async () => {
    const requested: Array<string> = [];
    let permissionLoads = 0;
    server.use(...signedIn(), ...lists(), deleteGroups(requested));
    // Counts the loads of the permissions list, which the delete invalidates.
    server.use(
      http.get("*/api/v1/identities/:identityID/permissions", () => {
        permissionLoads += 1;
        return HttpResponse.json({ data: { id: testIdentity.id, allowedActions: allActions } });
      }),
    );
    const user = userEvent.setup();
    renderRoute("/groups");

    await findRows();
    const before = permissionLoads;
    await deleteSelected(user, [admins.id]);

    expect(await screen.findByText(m.groupDeleted({ name: "admins" }))).toBeInTheDocument();
    expect(requested).toEqual([admins.id]);
    expect(await rowIds()).toEqual([hidden.id, builders.id]);
    await waitFor(() => {
      expect(permissionLoads).toBeGreaterThan(before);
    });
  });

  it("reports a partly failed delete and keeps the groups it couldn't delete", async () => {
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists(), deleteGroups(requested, [hidden.id]));
    const user = userEvent.setup();
    renderRoute("/groups");

    await deleteSelected(user, [builders.id, hidden.id]);

    expect(
      await screen.findByText(m.groupsDeletedPartly({ deleted: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(requested.toSorted()).toEqual([builders.id, hidden.id].toSorted());
    await waitFor(async () => {
      expect(await rowIds()).toEqual([hidden.id, admins.id]);
    });
  });

  it("deletes several groups", async () => {
    server.use(...signedIn(), ...lists(), deleteGroups([]));
    const user = userEvent.setup();
    renderRoute("/groups");

    await deleteSelected(user, [builders.id, hidden.id]);

    expect(await screen.findByText(m.groupsDeleted({ count: 2 }))).toBeInTheDocument();
    expect(await rowIds()).toEqual([admins.id]);
  });
});

// The list of an actor that may only read: no group allows it anything, and the permissions list
// has only the reads.
describe("/groups as a reader", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = groups.map((group) => ({ ...group, allowedActions: [] }));
  });

  function signedInAsReader() {
    server.use(...signedIn(), ...lists());
    server.use(permissions(["group:read", "identity:read"]));
  }

  it("doesn't offer to create a group", async () => {
    signedInAsReader();
    renderRoute("/groups");

    await findRows();
    expect(screen.queryByRole("button", { name: m.groupNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to create the first group either", async () => {
    stored = [];
    signedInAsReader();
    renderRoute("/groups");

    expect(await screen.findByText(m.groupsEmpty())).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.groupNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to delete", async () => {
    signedInAsReader();
    const user = userEvent.setup();
    renderRoute("/groups");

    await findRows();
    await user.click(within(rowOf(admins.id)).getByRole("checkbox"));
    expect(screen.getByText(m.dataTableSelected({ count: 1 }))).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.dataTableDelete() })).not.toBeInTheDocument();
  });

  it("hides the Groups entry without group:read", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions(["identity:read"]));
    renderRoute("/");

    const section = await screen.findByRole("list", { name: m.administration() });
    expect(within(section).queryByRole("link", { name: m.groups() })).not.toBeInTheDocument();
  });
});
