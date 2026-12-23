import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { signedIn, testIdentity } from "@/test/session.ts";

const repositoryId = "00000000-0000-4000-8000-000000000401";
const groupId = "00000000-0000-4000-8000-0000000000c1";

// Whether the API answers the list that a test fails, and how often it was asked for it.
const api = { isDown: true, requests: 0 };

// Answers the list at path with 500 while the API is down, else with data.
function flaky(path: string, data: Array<object>) {
  return http.get(path, () => {
    api.requests++;
    return api.isDown
      ? HttpResponse.json(
          { type: "about:blank", title: "Internal Server Error", status: 500 },
          { status: 500, headers: { "Content-Type": "application/problem+json" } },
        )
      : list(data);
  });
}

function list(data: Array<object>) {
  return HttpResponse.json({ data, pagination: { offset: 0, limit: 100, nextOffset: null } });
}

// Answers every list that no other handler takes with an empty one: the last of the handlers, since
// the first that matches answers.
const emptyLists = http.get("/api/v1/*", () => list([]));

const group = { id: groupId, name: "platform", allowedActions: ["group:readMembers"] };
const repository = {
  id: repositoryId,
  name: "internal",
  format: "deb",
  allowedActions: ["repository:readDistributions"],
};

describe("a page that fails to load", () => {
  beforeEach(() => {
    api.isDown = true;
    api.requests = 0;
    // React and the router log the errors that the error page catches.
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
    server.use(...signedIn(), ...dashboard(), emptyLists);
  });

  it("says so in the app's frame, and loads the page again", async () => {
    const user = userEvent.setup();
    server.use(flaky("/api/v1/groups", [group]));
    renderRoute("/groups");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.loadFailed() }),
    ).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: m.mainNavigation() })).toBeInTheDocument();

    api.isDown = false;
    await user.click(screen.getByRole("button", { name: m.tryAgain() }));

    expect(await screen.findByRole("row", { name: "platform" })).toBeInTheDocument();
    expect(screen.queryByText(m.loadFailed())).not.toBeInTheDocument();
  });

  it("asks the API again on the next visit", async () => {
    const user = userEvent.setup();
    server.use(flaky("/api/v1/groups", [group]));
    renderRoute("/groups");
    await screen.findByText(m.loadFailed());

    api.isDown = false;
    const navigation = screen.getByRole("navigation", { name: m.mainNavigation() });
    await user.click(within(navigation).getByRole("link", { name: m.dashboard() }));
    await screen.findByRole("heading", { level: 1, name: m.dashboard() });
    await user.click(within(navigation).getByRole("link", { name: m.groups() }));

    expect(await screen.findByRole("row", { name: "platform" })).toBeInTheDocument();
  });

  it("says so without the frame when the session's check fails, and checks it again", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("/api/v1/sessions/current", () =>
        api.isDown ? HttpResponse.json({ status: 502 }, { status: 502 }) : undefined,
      ),
    );
    renderRoute("/");

    expect(await screen.findByText(m.loadFailed())).toBeInTheDocument();
    expect(screen.queryByRole("navigation")).not.toBeInTheDocument();

    api.isDown = false;
    await user.click(screen.getByRole("button", { name: m.tryAgain() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.dashboard() }),
    ).toBeInTheDocument();
  });
});

describe("a tab whose list fails to load", () => {
  beforeEach(() => {
    api.isDown = true;
    api.requests = 0;
    server.use(
      ...signedIn(),
      http.get("/api/v1/identities", () => list([{ ...testIdentity, allowedActions: [] }])),
      http.get("/api/v1/groups", ({ request }) =>
        new URL(request.url).searchParams.has("member") ? undefined : list([group]),
      ),
      http.get("/api/v1/repositories", () => list([repository])),
      http.get("/api/v1/identities/:id/password", () =>
        HttpResponse.json({ status: 404 }, { status: 404 }),
      ),
      emptyLists,
    );
  });

  it.each([
    {
      tab: "an identity's API keys",
      page: `/identities/${testIdentity.id}?tab=api-keys`,
      path: "/api/v1/identities/:id/api-keys",
      row: { id: "00000000-0000-4000-8000-0000000000a1", name: "ci" },
      name: "ci",
      empty: m.apiKeysEmpty,
    },
    {
      tab: "an identity's sessions",
      page: `/identities/${testIdentity.id}?tab=sessions`,
      path: "/api/v1/identities/:id/sessions",
      row: { id: "00000000-0000-4000-8000-0000000000d1", userAgent: "curl/8.17.0" },
      name: "curl/8.17.0",
      empty: m.sessionsEmpty,
    },
    {
      tab: "an identity's groups",
      page: `/identities/${testIdentity.id}?tab=groups`,
      path: "/api/v1/groups",
      row: group,
      name: "platform",
      empty: m.identityGroupsEmpty,
    },
    {
      tab: "a group's members",
      page: `/groups/${groupId}`,
      path: "/api/v1/groups/:id/members",
      row: { identityId: testIdentity.id, createdAt: "2026-11-01T10:00:00Z" },
      name: testIdentity.displayName,
      empty: m.groupMembersEmpty,
    },
    {
      tab: "a repository's packages",
      page: `/repositories/${repositoryId}`,
      path: "/api/v1/repositories/:id/packages",
      row: { id: "00000000-0000-4000-8000-000000000501", name: "hello", version: "2.10-3" },
      name: /hello/,
      empty: m.packagesEmpty,
    },
    {
      tab: "a repository's distributions",
      page: `/repositories/${repositoryId}?tab=distributions`,
      path: "/api/v1/repositories/:id/distributions",
      row: { name: "bookworm", createdAt: "2026-11-01T10:00:00Z" },
      name: "bookworm",
      empty: m.repositoryDistributionsEmpty,
    },
  ])("says so for $tab, and loads it again", async ({ page, path, row, name, empty }) => {
    const user = userEvent.setup();
    // The groups' list serves the page of a group too: only an identity's groups fail.
    server.use(
      path === "/api/v1/groups"
        ? http.get(path, ({ request }) => {
            if (!new URL(request.url).searchParams.has("member")) {
              return undefined;
            }
            return api.isDown ? HttpResponse.json({ status: 500 }, { status: 500 }) : list([row]);
          })
        : flaky(path, [row]),
    );
    renderRoute(page);

    expect(await screen.findByText(m.dataTableLoadFailed())).toBeInTheDocument();
    expect(screen.queryByText(empty())).not.toBeInTheDocument();

    api.isDown = false;
    await user.click(screen.getByRole("button", { name: m.tryAgain() }));

    expect(await screen.findByRole("row", { name })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText(m.dataTableLoadFailed())).not.toBeInTheDocument();
    });
  });
});
