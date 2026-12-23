import { screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { identityGroupsQueryKey } from "@/features/groups/api/groups-collection.ts";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { createTestClients } from "@/test/clients.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

// grace, whose groups the tab shows, and ada, the signed-in identity, who created them.
const grace: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  allowedActions: [],
};
const ada: IdentityResponse = { ...testIdentity, allowedActions: [] };

const groupPath = `/identities/${grace.id}?tab=groups`;

// platform and ops, which grace is a member of, the oldest first.
const platform: GroupResponse = {
  id: "00000000-0000-4000-8000-0000000000c1",
  name: "platform",
  createdBy: ada.id,
  createdAt: "2026-11-01T10:00:00Z",
  allowedActions: [],
};
const ops: GroupResponse = {
  id: "00000000-0000-4000-8000-0000000000c2",
  name: "ops",
  createdBy: grace.id,
  createdAt: "2026-11-02T10:00:00Z",
  allowedActions: [],
};

// The identities, and grace's API keys and sessions, which the page loads with its groups: none.
function listIdentities() {
  return [
    getListIdentitiesMockHandler({
      data: [ada, grace],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/identities/:id/password", () =>
      HttpResponse.json(
        { type: "about:blank", title: "Not Found", status: 404 },
        { status: 404, headers: { "Content-Type": "application/problem+json" } },
      ),
    ),
    http.get("/api/v1/identities/:id/sessions", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    http.get("/api/v1/identities/:id/api-keys", () =>
      HttpResponse.json({
        data: [],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
  ];
}

// Answers the groups that the list handler's member filter selects: the array is read at each
// request, so a test can change it, and the requests' URLs are recorded.
function listGroups(groups: Array<GroupResponse>, requests: Array<string> = []) {
  return http.get("/api/v1/groups", ({ request }) => {
    requests.push(request.url);
    return HttpResponse.json({
      data: groups,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    });
  });
}

// Signs in as ada, who may do everything by default, with the groups of grace.
function setUp(groups: Array<GroupResponse>, requests: Array<string> = []) {
  server.use(...signedIn(), ...listIdentities(), listGroups(groups, requests));
}

async function findGroups() {
  const grid = await screen.findByRole("grid", { name: m.groups() });
  return within(grid).getAllByRole("row");
}

describe("/identities/$id's groups tab", () => {
  it("lists the groups that the identity is a member of", async () => {
    const requests: Array<string> = [];
    setUp([platform, ops], requests);

    renderRoute(groupPath);

    await findGroups();
    expect(screen.getByRole("row", { name: "platform" })).toBeInTheDocument();
    expect(screen.getByRole("row", { name: "ops" })).toBeInTheDocument();
    expect(requests.some((url) => new URL(url).searchParams.get("member") === grace.id)).toBe(true);
  });

  it("orders the groups by name, whatever their ids", async () => {
    setUp([platform, ops, { ...ops, id: "00000000-0000-4000-8000-0000000000c0", name: "web" }]);

    renderRoute(groupPath);

    const rows = await findGroups();
    expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["ops", "platform", "web"]);
  });

  it("says that the identity is in no group", async () => {
    setUp([]);

    renderRoute(groupPath);

    expect(await screen.findByText(m.identityGroupsEmpty())).toBeInTheDocument();
  });

  it("hides the tab from an actor that may not read group members", async () => {
    const requests: Array<string> = [];
    setUp([platform], requests);
    server.use(permissions(allActions.filter((action) => action !== "group:readMembers")));

    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("tab", { name: m.apiKeys() });
    expect(screen.queryByRole("tab", { name: m.groups() })).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("refreshes the list once the identity's groups are invalidated", async () => {
    const groups = [platform];
    const clients = createTestClients();
    setUp(groups);

    renderRoute(groupPath, clients);
    await findGroups();
    expect(screen.queryByRole("row", { name: "ops" })).not.toBeInTheDocument();

    // A member added or removed on a group's page invalidates the identity's query key.
    groups.push(ops);
    await clients.queryClient.invalidateQueries({ queryKey: identityGroupsQueryKey(grace.id) });

    expect(await screen.findByRole("row", { name: "ops" })).toBeInTheDocument();
  });
});
