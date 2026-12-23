import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListGroupMembersQueryKey } from "@/api/gen/client/groups/groups.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import { toastQueue } from "@/components/ui/toast";
import { identityGroupsQueryKey } from "@/features/groups/api/groups-collection.ts";
import { m } from "@/paraglide/messages.js";
import { createTestClients } from "@/test/clients.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { signedIn, testIdentity } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";

const day = 24 * 60 * 60 * 1000;

function daysAgo(days: number) {
  return new Date(Date.now() - days * day).toISOString();
}

// grace, a member; ada, the signed-in identity, a member who added the others; and a member whose
// identity the actor can't read.
const grace = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  displayName: "Grace Hopper",
} satisfies IdentityResponse;
const ada = testIdentity;
const unreadableId = "00000000-0000-4000-8000-000000000099";

// builders, whose members the actor may read, add and remove.
const builders: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000101",
  name: "builders",
  allowedActions: Object.values(GroupResponseAllowedActionsItem),
};

// The members in the order they were added: ada first, then grace, then the unreadable one.
const adaMember: MemberResponse = { identityId: ada.id, createdBy: ada.id, createdAt: daysAgo(10) };
const graceMember: MemberResponse = {
  identityId: grace.id,
  createdBy: ada.id,
  createdAt: daysAgo(2),
};
const unreadableMember: MemberResponse = {
  identityId: unreadableId,
  createdBy: ada.id,
  createdAt: daysAgo(1),
};

// The members that the API has: the list handler answers them, the removals drop from them.
let stored: Array<MemberResponse> = [];

// The API's lists: the group, the identities, and the group's members, whose requests it records.
function lists(group: GroupResponse, requests: Array<string> = []) {
  return [
    getListGroupsMockHandler({
      data: [group],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [ada, grace],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/groups/:id/members", ({ request }) => {
      requests.push(request.url);
      return HttpResponse.json({
        data: stored,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  ];
}

// Answers a removal with 204, or with a problem of this status for the identities in failing, and
// records the removed identities' ids.
function removeMembers(removed: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete("/api/v1/groups/:id/members/:identityId", ({ params }) => {
    const id = String(params.identityId);
    const status = failing[id];
    if (status !== undefined) {
      return HttpResponse.json(
        { type: "about:blank", title: "Failed", status },
        { status, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    removed.push(id);
    stored = stored.filter((member) => member.identityId !== id);
    return new HttpResponse(null, { status: 204 });
  });
}

// Answers an add with 204, or with a problem of this status and type, and records the added
// identities' ids, whom the list handler then answers too.
function addMembers(added: Array<string>, failure?: { status: number; type?: string }) {
  return http.put("/api/v1/groups/:id/members/:identityId", ({ params }) => {
    if (failure !== undefined) {
      return HttpResponse.json(
        { type: failure.type ?? "about:blank", title: "Failed", status: failure.status },
        { status: failure.status, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    const id = String(params.identityId);
    added.push(id);
    stored = [
      ...stored,
      { identityId: id, createdBy: ada.id, createdAt: new Date().toISOString() },
    ];
    return new HttpResponse(null, { status: 204 });
  });
}

// Counts the requests for the signed-in identity's permissions and for the list of groups, whose
// allowedActions a change of its own memberships changes, until stop.
function countAccessRequests() {
  const counts = { permissions: 0, groups: 0 };
  const onRequest = ({ request }: { request: Request }) => {
    const { pathname, searchParams } = new URL(request.url);
    if (pathname.endsWith("/permissions")) {
      counts.permissions += 1;
    } else if (pathname === "/api/v1/groups" && !searchParams.has("member")) {
      counts.groups += 1;
    }
  };
  server.events.on("request:start", onRequest);
  return {
    counts,
    stop: () => {
      server.events.removeListener("request:start", onRequest);
    },
  };
}

// Opens the add member dialog from the toolbar, or the empty state, and picks the identity of this
// name.
async function pickMember(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(await screen.findByRole("button", { name: m.groupMemberAdd() }));
  const dialog = await screen.findByRole("dialog", { name: m.groupMemberAdd() });
  await user.type(within(dialog).getByRole("combobox", { name: m.groupMemberIdentity() }), name);
  await user.click(await screen.findByRole("option", { name: new RegExp(`^${name}`) }));
  return dialog;
}

async function findMembers() {
  const grid = await screen.findByRole("grid", { name: m.groupMembers() });
  return within(grid).getAllByRole("row");
}

function rowOf(name: string) {
  return screen.getByRole("row", { name });
}

// Selects the rows of these members, then presses Remove and confirms the dialog.
async function removeSelected(user: ReturnType<typeof userEvent.setup>, names: Array<string>) {
  await findMembers();
  for (const name of names) {
    await user.click(within(rowOf(name)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.groupMemberRemove() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.groupMembersRemoveTitle({ count: names.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.groupMemberRemove() }));
}

describe("/groups/$id's members", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [adaMember, graceMember, unreadableMember];
  });

  it("lists the members in the order added, with their properties", async () => {
    // In another order than added: the tab orders them itself.
    stored = [graceMember, unreadableMember, adaMember];
    server.use(...signedIn(), ...lists(builders));
    renderRoute(`/groups/${builders.id}`);

    expect(await screen.findByRole("tab", { name: m.groupMembers() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const rows = await findMembers();
    expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual([
      ada.displayName,
      grace.displayName,
      unreadableId,
    ]);
    // No Display popover in the tab.
    expect(screen.queryByRole("button", { name: m.dataTableDisplay() })).not.toBeInTheDocument();

    const adaRow = within(rowOf(ada.displayName));
    expect(adaRow.getByText(m.identityYou())).toBeInTheDocument();
    const graceRow = within(rowOf(grace.displayName));
    expect(graceRow.queryByText(m.identityYou())).not.toBeInTheDocument();
    expect(graceRow.getByText("grace")).toBeInTheDocument();
    expect(graceRow.getByText(ada.displayName)).toBeInTheDocument();
    expect(graceRow.getByText("2 days ago")).toBeInTheDocument();
    expect(graceRow.getByRole("link", { name: grace.displayName })).toHaveAttribute(
      "href",
      `/identities/${grace.id}`,
    );
    expect(screen.getByRole("button", { name: m.groupMemberAdd() })).toBeInTheDocument();
  });

  it("marks only the disabled members", async () => {
    server.use(...signedIn(), ...lists(builders));
    server.use(
      getListIdentitiesMockHandler({
        data: [
          { ...ada, disabled: false },
          { ...grace, disabled: true },
        ],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    expect(within(rowOf(grace.displayName)).getByText(m.identityDisabled())).toBeInTheDocument();
    // Neither ada nor the member whose identity can't be read.
    expect(screen.getAllByText(m.identityDisabled())).toHaveLength(1);
  });

  it("shows the empty state, with Add member where the actor may add one", async () => {
    stored = [];
    server.use(...signedIn(), ...lists(builders));
    renderRoute(`/groups/${builders.id}`);

    expect(await screen.findByText(m.groupMembersEmpty())).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.groupMemberAdd() })).toBeInTheDocument();
  });

  it("shows a reader the members without Add member or Remove", async () => {
    server.use(...signedIn(), ...lists({ ...builders, allowedActions: ["group:readMembers"] }));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    expect(screen.queryByRole("button", { name: m.groupMemberAdd() })).not.toBeInTheDocument();
    // Without removals, the rows aren't selectable.
    expect(within(rowOf(grace.displayName)).queryByRole("checkbox")).not.toBeInTheDocument();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(grace.displayName) });
    expect(screen.queryByRole("menuitem", { name: m.groupMemberRemove() })).not.toBeInTheDocument();
  });

  it("shows an actor that may only add members the tab, without loading the list", async () => {
    const requests: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists({ ...builders, allowedActions: ["group:addMember"] }, requests),
    );
    renderRoute(`/groups/${builders.id}`);

    expect(await screen.findByRole("tab", { name: m.groupMembers() })).toBeInTheDocument();
    // The group may have members, which the actor can't see.
    expect(screen.getByText(m.groupMembersHidden())).toBeInTheDocument();
    expect(screen.queryByText(m.groupMembersEmpty())).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.groupMemberAdd() })).toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("hides the tab bar without a visible tab, and doesn't load the members", async () => {
    const requests: Array<string> = [];
    server.use(...signedIn(), ...lists({ ...builders, allowedActions: [] }, requests));
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
    expect(screen.queryByText(m.groupMembers())).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("selects the members tab for a tab in the URL that isn't there", async () => {
    server.use(...signedIn(), ...lists(builders));
    const { router } = renderRoute(`/groups/${builders.id}?tab=settings`);

    expect(await screen.findByRole("tab", { name: m.groupMembers() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(router.state.location.search).toEqual({});
  });

  it("removes a member, says so, and refreshes the identity's groups", async () => {
    const removed: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), removeMembers(removed));
    const clients = createTestClients();
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`, clients);
    // The identity page's list of grace's groups, as if it had loaded.
    clients.queryClient.setQueryData(identityGroupsQueryKey(grace.id), []);

    await findMembers();
    await user.pointer({ keys: "[MouseRight]", target: rowOf(grace.displayName) });
    await user.click(await screen.findByRole("menuitem", { name: m.groupMemberRemove() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.groupMembersRemoveTitle({ count: 1 }),
    });
    expect(within(dialog).getByText(m.groupMembersRemoveDescription())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberRemove() }));

    expect(
      await screen.findByText(m.groupMemberRemoved({ name: grace.displayName })),
    ).toBeInTheDocument();
    expect(removed).toEqual([grace.id]);
    await waitFor(() => {
      expect(screen.queryByRole("row", { name: grace.displayName })).not.toBeInTheDocument();
    });
    expect(clients.queryClient.getQueryState(identityGroupsQueryKey(grace.id))?.isInvalidated).toBe(
      true,
    );
  });

  it("removes several members and keeps the one whose removal failed", async () => {
    const removed: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), removeMembers(removed, { [unreadableId]: 500 }));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await removeSelected(user, [grace.displayName, unreadableId]);

    expect(
      await screen.findByText(m.groupMembersRemovedPartly({ removed: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(removed).toEqual([grace.id]);
    await waitFor(async () => {
      const rows = await findMembers();
      expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual([
        ada.displayName,
        unreadableId,
      ]);
    });
  });

  it("says so when the actor may not remove the member", async () => {
    server.use(...signedIn(), ...lists(builders), removeMembers([], { [grace.id]: 403 }));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await removeSelected(user, [grace.displayName]);

    expect(
      await screen.findByText(m.groupMembersRemoveForbidden({ count: 1 })),
    ).toBeInTheDocument();
  });

  it("refreshes the permissions and the groups after removing the signed-in identity", async () => {
    const removed: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), removeMembers(removed));
    const { counts, stop } = countAccessRequests();
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    await user.click(within(rowOf(ada.displayName)).getByRole("checkbox"));
    await user.click(screen.getByRole("button", { name: m.groupMemberRemove() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.groupMembersRemoveTitle({ count: 1 }),
    });
    const before = { ...counts };
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberRemove() }));

    expect(
      await screen.findByText(m.groupMemberRemoved({ name: ada.displayName })),
    ).toBeInTheDocument();
    expect(removed).toEqual([ada.id]);
    await waitFor(() => {
      expect(counts.permissions).toBeGreaterThan(before.permissions);
      expect(counts.groups).toBeGreaterThan(before.groups);
    });
    stop();
  });

  it("adds a member, says so, and refreshes the members and the identity's groups", async () => {
    stored = [adaMember];
    const added: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), addMembers(added));
    const clients = createTestClients();
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`, clients);
    // The identity page's list of grace's groups, as if it had loaded.
    clients.queryClient.setQueryData(identityGroupsQueryKey(grace.id), []);

    await findMembers();
    const dialog = await pickMember(user, grace.displayName);
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberAddSubmit() }));

    expect(
      await screen.findByText(m.groupMemberAdded({ name: grace.displayName })),
    ).toBeInTheDocument();
    expect(added).toEqual([grace.id]);
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: m.groupMemberAdd() })).not.toBeInTheDocument();
    });
    expect(await screen.findByRole("row", { name: grace.displayName })).toBeInTheDocument();
    expect(clients.queryClient.getQueryState(identityGroupsQueryKey(grace.id))?.isInvalidated).toBe(
      true,
    );
  });

  it("adds an identity that became a member after it was picked", async () => {
    stored = [adaMember];
    const added: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), addMembers(added));
    const clients = createTestClients();
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`, clients);

    await findMembers();
    const dialog = await pickMember(user, grace.displayName);
    // Another tab adds grace, and a refetch, as on the window's focus, loads her as a member.
    stored = [adaMember, graceMember];
    await clients.queryClient.refetchQueries({
      queryKey: getListGroupMembersQueryKey(builders.id),
    });
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberAddSubmit() }));

    expect(
      await screen.findByText(m.groupMemberAdded({ name: grace.displayName })),
    ).toBeInTheDocument();
    expect(added).toEqual([grace.id]);
    expect(screen.queryByText(m.groupMemberIdentityNotFound())).not.toBeInTheDocument();
  });

  it("offers only the identities that aren't members yet", async () => {
    server.use(...signedIn(), ...lists(builders));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    await user.click(screen.getByRole("button", { name: m.groupMemberAdd() }));
    const dialog = await screen.findByRole("dialog", { name: m.groupMemberAdd() });
    await user.type(within(dialog).getByRole("combobox", { name: m.groupMemberIdentity() }), "a");

    // Its options would be named by grace's and ada's names.
    expect(await screen.findByText(m.noResults())).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: /Grace|Ada/ })).not.toBeInTheDocument();
  });

  it("refreshes the permissions and the groups after adding the signed-in identity", async () => {
    stored = [];
    const added: Array<string> = [];
    server.use(...signedIn(), ...lists(builders), addMembers(added));
    const { counts, stop } = countAccessRequests();
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    // From the empty state.
    expect(await screen.findByText(m.groupMembersEmpty())).toBeInTheDocument();
    const dialog = await pickMember(user, ada.displayName);
    const before = { ...counts };
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberAddSubmit() }));

    expect(
      await screen.findByText(m.groupMemberAdded({ name: ada.displayName })),
    ).toBeInTheDocument();
    expect(added).toEqual([ada.id]);
    await waitFor(() => {
      expect(counts.permissions).toBeGreaterThan(before.permissions);
      expect(counts.groups).toBeGreaterThan(before.groups);
    });
    stop();
  });

  it("shows an identity that the API doesn't find on the field, and keeps the dialog", async () => {
    stored = [adaMember];
    server.use(
      ...signedIn(),
      ...lists(builders),
      addMembers([], { status: 404, type: "https://pkgsilo/problems/identity-not-found" }),
    );
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    const dialog = await pickMember(user, grace.displayName);
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberAddSubmit() }));

    const input = within(dialog).getByRole("combobox", { name: m.groupMemberIdentity() });
    await waitFor(() => {
      expect(input).toHaveAccessibleDescription(m.groupMemberIdentityNotFound());
    });
    expect(input).toHaveValue(grace.displayName);
    expect(screen.getByRole("dialog", { name: m.groupMemberAdd() })).toBeInTheDocument();
  });

  it("says so when the actor may not add the member, and keeps the dialog", async () => {
    stored = [adaMember];
    server.use(...signedIn(), ...lists(builders), addMembers([], { status: 403 }));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await findMembers();
    const dialog = await pickMember(user, grace.displayName);
    await user.click(within(dialog).getByRole("button", { name: m.groupMemberAddSubmit() }));

    expect(await screen.findByText(m.groupMemberAddForbidden())).toBeInTheDocument();
    expect(within(dialog).getByRole("combobox", { name: m.groupMemberIdentity() })).toHaveValue(
      grace.displayName,
    );
  });
});
