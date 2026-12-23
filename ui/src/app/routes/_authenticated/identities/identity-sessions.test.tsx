import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";

const hour = 60 * 60 * 1000;

function hoursAgo(hours: number) {
  return new Date(Date.now() - hours * hour).toISOString();
}

// ada, the signed-in identity, and grace, whom she may disable and whose password she may reset.
const ada: IdentityResponse = { ...testIdentity, allowedActions: [] };
const grace: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  disabled: false,
  allowedActions: ["identity:update:disabled"],
};

// The current session, which signedIn() is signed in with, and two others: the phone is the last
// used, the script the first.
const current: SessionResponse = {
  id: "00000000-0000-4000-8000-000000000001",
  userAgent: "Firefox",
  clientIp: "192.0.2.1",
  lastSeenAt: hoursAgo(2),
  createdAt: hoursAgo(5),
  allowedActions: ["session:delete"],
};
const phone: SessionResponse = {
  id: "00000000-0000-4000-8000-0000000000d1",
  userAgent: "Phone",
  clientIp: "192.0.2.2",
  lastSeenAt: hoursAgo(1),
  createdAt: hoursAgo(9),
  allowedActions: ["session:delete"],
};
const script: SessionResponse = {
  id: "00000000-0000-4000-8000-0000000000d2",
  userAgent: "",
  clientIp: null,
  lastSeenAt: hoursAgo(3),
  createdAt: hoursAgo(4),
  allowedActions: ["session:delete"],
};

function problem(status: number) {
  return HttpResponse.json(
    { type: "about:blank", title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Signs in as ada, who may do everything, with these sessions, which the handler reads at each
// request, so that a test can change them; the page's other lists are empty. Records the requests.
function setUp(sessions: Array<SessionResponse>, requests: Array<string> = []) {
  const empty = () =>
    HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } });
  server.use(
    ...signedIn(),
    getListIdentitiesMockHandler({
      data: [ada, grace],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/identities/:id/password", () => problem(404)),
    http.get("/api/v1/identities/:id/api-keys", empty),
    http.get("/api/v1/groups", empty),
    http.get("/api/v1/identities/:id/sessions", ({ request }) => {
      requests.push(new URL(request.url).pathname);
      return HttpResponse.json({
        data: sessions,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      });
    }),
  );
}

// Answers the end of a session with 204, or with a problem of this status for the ones in failing,
// and records the ended ones' ids.
function endSessions(ended: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete("/api/v1/identities/:id/sessions/:sessionId", ({ params }) => {
    const id = String(params.sessionId);
    const status = failing[id];
    if (status !== undefined) {
      return problem(status);
    }
    ended.push(id);
    return new HttpResponse(null, { status: 204 });
  });
}

async function findSessions() {
  const grid = await screen.findByRole("grid", { name: m.sessions() });
  return within(grid).getAllByRole("row");
}

async function names() {
  return (await findSessions()).map((row) => row.getAttribute("aria-label"));
}

function rowOf(name: string) {
  return screen.getByRole("row", { name });
}

// Selects the rows of these sessions, then presses "End session" and confirms the dialog, which
// asks about count of them.
async function endSelected(
  user: ReturnType<typeof userEvent.setup>,
  selected: Array<string>,
  count = selected.length,
) {
  await findSessions();
  for (const name of selected) {
    await user.click(within(rowOf(name)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.sessionEnd() }));
  const dialog = await screen.findByRole("alertdialog", { name: m.sessionsEndTitle({ count }) });
  await user.click(within(dialog).getByRole("button", { name: m.sessionEnd() }));
}

const ownPath = `/identities/${ada.id}?tab=sessions`;

describe("/identities/$id's sessions", () => {
  beforeEach(() => {
    toastQueue.clear();
  });

  it("lists the sessions, the last used first, after the API keys tab", async () => {
    setUp([script, current, phone]);
    renderRoute(ownPath);

    expect(await names()).toEqual(["Phone", "Firefox", m.sessionUnknownClient()]);
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      m.apiKeys(),
      m.sessions(),
      m.groups(),
    ]);
    expect(screen.getByRole("tab", { name: m.sessions() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const row = within(rowOf("Phone"));
    expect(row.getByText("192.0.2.2")).toBeInTheDocument();
    expect(row.getByText("1 hour ago")).toBeInTheDocument();
    expect(row.getByText("9 hours ago")).toBeInTheDocument();
    expect(row.queryByText(m.sessionCurrent())).not.toBeInTheDocument();
    expect(within(rowOf("Firefox")).getByText(m.sessionCurrent())).toBeInTheDocument();
  });

  it("shows no chip for a field that's missing or hidden", async () => {
    setUp([script, { id: phone.id, allowedActions: [] }]);
    renderRoute(ownPath);

    const [withoutIp, hidden] = await findSessions();
    expect(within(withoutIp).queryByText(m.sessionClientIp(), { exact: false })).toBeNull();
    expect(within(withoutIp).getByText("3 hours ago")).toBeInTheDocument();
    expect(hidden).toHaveAccessibleName(m.sessionUnknownClient());
    expect(within(hidden).queryAllByRole("button")).toEqual([]);
  });

  it("loads another identity's sessions", async () => {
    const requests: Array<string> = [];
    setUp([phone], requests);
    renderRoute(`/identities/${grace.id}?tab=sessions`);

    expect(await names()).toEqual(["Phone"]);
    expect(requests).toEqual([`/api/v1/identities/${grace.id}/sessions`]);
  });

  it("hides the tab without session:read, and doesn't load the sessions", async () => {
    const requests: Array<string> = [];
    setUp([phone], requests);
    server.use(permissions(allActions.filter((action) => action !== "session:read")));
    renderRoute(ownPath);

    // The first visible tab instead.
    expect(await screen.findByRole("tab", { name: m.apiKeys() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByRole("tab", { name: m.sessions() })).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("ends a session and says so", async () => {
    const ended: Array<string> = [];
    setUp([current, phone, script]);
    server.use(endSessions(ended));
    const user = userEvent.setup();
    renderRoute(ownPath);

    await endSelected(user, ["Phone"]);

    expect(await screen.findByText(m.sessionsEnded({ count: 1 }))).toBeInTheDocument();
    expect(ended).toEqual([phone.id]);
    expect(await names()).toEqual(["Firefox", m.sessionUnknownClient()]);
  });

  it("leaves the current session out when it's selected with others", async () => {
    const ended: Array<string> = [];
    setUp([current, phone, script]);
    server.use(endSessions(ended));
    const user = userEvent.setup();
    renderRoute(ownPath);

    await endSelected(user, ["Firefox", "Phone", m.sessionUnknownClient()], 2);

    expect(await screen.findByText(m.sessionsEnded({ count: 2 }))).toBeInTheDocument();
    expect(ended.toSorted()).toEqual([phone.id, script.id]);
    expect(await names()).toEqual(["Firefox"]);
  });

  it("offers no end for the current session, or one that doesn't allow it", async () => {
    setUp([current, { ...phone, allowedActions: [] }]);
    const user = userEvent.setup();
    renderRoute(ownPath);

    await findSessions();
    await user.click(within(rowOf("Firefox")).getByRole("checkbox"));
    await user.click(within(rowOf("Phone")).getByRole("checkbox"));

    expect(screen.getByText(m.dataTableSelected({ count: 2 }))).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.sessionEnd() })).not.toBeInTheDocument();
  });

  it("keeps the session whose end failed, and drops one that isn't found without counting it", async () => {
    setUp([
      phone,
      script,
      { ...phone, id: "00000000-0000-4000-8000-0000000000d3", userAgent: "Old" },
    ]);
    server.use(endSessions([], { [phone.id]: 500, [script.id]: 404 }));
    const user = userEvent.setup();
    renderRoute(ownPath);

    await endSelected(user, ["Phone", "Old", m.sessionUnknownClient()]);

    expect(
      await screen.findByText(m.sessionsEndedPartly({ ended: 1, count: 3 })),
    ).toBeInTheDocument();
    expect(await names()).toEqual(["Phone"]);
  });

  it.each([
    { status: 403, message: m.sessionsEndForbidden },
    { status: 500, message: m.sessionsEndFailed },
  ])("says so when ending the session fails with $status", async ({ status, message }) => {
    setUp([phone]);
    server.use(endSessions([], { [phone.id]: status }));
    const user = userEvent.setup();
    renderRoute(ownPath);

    await endSelected(user, ["Phone"]);

    expect(await screen.findByText(message({ count: 1 }))).toBeInTheDocument();
    expect(await names()).toEqual(["Phone"]);
  });

  it.each([
    { name: "a session", sessions: [phone], selected: ["Phone"] },
    {
      name: "several sessions",
      sessions: [phone, script],
      selected: ["Phone", m.sessionUnknownClient()],
    },
  ])("doesn't say that $name ended when the API finds none", async ({ sessions, selected }) => {
    setUp(sessions);
    server.use(endSessions([], { [phone.id]: 404, [script.id]: 404 }));
    const user = userEvent.setup();
    renderRoute(ownPath);

    await endSelected(user, selected);

    const count = selected.length;
    expect(await screen.findByText(m.sessionsEndNotFound({ count }))).toBeInTheDocument();
    expect(screen.queryByText(m.sessionsEnded({ count }))).not.toBeInTheDocument();
    expect(await screen.findByText(m.sessionsEmpty())).toBeInTheDocument();
  });

  it("shows no sessions anymore once the identity is disabled", async () => {
    const sessions = [phone];
    setUp(sessions);
    server.use(
      http.patch("/api/v1/identities/:id", () => {
        sessions.length = 0;
        return HttpResponse.json({ data: { ...grace, disabled: true } });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}?tab=sessions`);

    await findSessions();
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityDisable() }));
    const dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: m.identityDisableConfirm() }));

    expect(await screen.findByText(m.sessionsEmpty())).toBeInTheDocument();
  });

  it("shows no sessions anymore once the identity's password is reset", async () => {
    const sessions = [phone];
    setUp(sessions);
    server.use(
      http.put("/api/v1/identities/:id/password", () => {
        sessions.length = 0;
        return HttpResponse.json({ data: { setAt: hoursAgo(0), allowedActions: [] } });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}?tab=sessions`);

    await findSessions();
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityPasswordReset() }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(m.passwordNew()), "new secret");
    await user.type(within(dialog).getByLabelText(m.passwordConfirm()), "new secret");
    await user.click(within(dialog).getByRole("button", { name: m.passwordReset() }));

    expect(await screen.findByText(m.sessionsEmpty())).toBeInTheDocument();
  });
});
