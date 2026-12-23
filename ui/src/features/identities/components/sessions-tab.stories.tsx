import { http, HttpResponse } from "msw";
import { Suspense } from "react";
import { expect, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { SessionsTab } from "@/features/identities/components/sessions-tab.tsx";
import { m } from "@/paraglide/messages.js";
import { signedIn, testIdentity } from "@/test/session.ts";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { ComponentProps } from "react";

function hoursAgo(hours: number) {
  return new Date(Date.now() - hours * 60 * 60 * 1000).toISOString();
}

const phoneAgent =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1";

// The session that signedIn() is signed in with, the last used; one of a phone, whose user agent is
// long; and one whose login sent no user agent, from an unknown address.
const sessions: Array<SessionResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000001",
    identityId: testIdentity.id,
    userAgent: "Firefox/145.0",
    clientIp: "192.0.2.17",
    lastSeenAt: hoursAgo(0.1),
    createdAt: hoursAgo(2),
    allowedActions: ["session:delete"],
  },
  {
    id: "00000000-0000-4000-8000-0000000000d1",
    identityId: testIdentity.id,
    userAgent: phoneAgent,
    clientIp: "2001:db8::4a:17",
    lastSeenAt: hoursAgo(0.5),
    createdAt: hoursAgo(9),
    allowedActions: ["session:delete"],
  },
  {
    id: "00000000-0000-4000-8000-0000000000d2",
    identityId: testIdentity.id,
    userAgent: "",
    clientIp: null,
    lastSeenAt: hoursAgo(0.8),
    createdAt: hoursAgo(1),
    allowedActions: ["session:delete"],
  },
];

// The sessions that the story's API has: the list answers them, the deletes drop from them.
let stored: Array<SessionResponse> = [];

// The tab with the app's toasts, which report the ended sessions. It suspends until the permissions
// have loaded, which the route's loader does in the app: without a boundary here, the story's clients
// would start anew each time.
function TabWithToasts(props: ComponentProps<typeof SessionsTab>) {
  return (
    <>
      <Suspense>
        <SessionsTab {...props} />
      </Suspense>
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: SessionsTab,
  args: { identityId: testIdentity.id },
  render: (args) => <TabWithToasts {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    stored = [...sessions];
    toastQueue.clear();
    msw.use(
      ...signedIn(),
      http.get("/api/v1/identities/:id/sessions", () =>
        HttpResponse.json({
          data: stored,
          pagination: { offset: 0, limit: 100, nextOffset: null },
        }),
      ),
      http.delete("/api/v1/identities/:id/sessions/:sessionId", ({ params }) => {
        stored = stored.filter((session) => session.id !== params["sessionId"]);
        return new HttpResponse(null, { status: 204 });
      }),
    );
  },
});

// The rows once they have loaded and faded in. The grid is found anew each time, since the one
// that shows the placeholders while the rows load is replaced.
async function shownRows(canvas: ReturnType<typeof within>) {
  await canvas.findByRole("grid", { name: m.sessions() });
  const rows = () => within(canvas.getByRole("grid", { name: m.sessions() })).getAllByRole("row");
  await waitFor(async () => {
    await expect(rows().at(-1)).toBeVisible();
    await expect(rows()[0].dataset["rowId"]).toBeDefined();
  });
  return rows();
}

function rowIds(rows: Array<HTMLElement>) {
  return rows.map((row) => row.dataset["rowId"]);
}

// The sessions, the last used first: the current one with its badge, and one without a user agent
// and an address.
export const Sessions = meta.story({
  play: async ({ canvas }) => {
    const rows = await shownRows(canvas);
    await expect(rowIds(rows)).toEqual(sessions.map(({ id }) => id));
    await waitFor(async () => {
      await expect(within(rows[0]).getByText(m.sessionCurrent())).toBeVisible();
    });
    await expect(within(rows[0]).getByText("192.0.2.17")).toBeVisible();
    await expect(within(rows[1]).queryByText(m.sessionCurrent())).toBeNull();
    await expect(within(rows[2]).getByText(m.sessionUnknownClient())).toBeVisible();
  },
});

// The current session can't be ended here: selecting it offers nothing.
export const CurrentSession = meta.story({
  beforeEach: () => {
    stored = [sessions[0]];
  },
  play: async ({ canvas, userEvent }) => {
    const [row] = await shownRows(canvas);
    await expect(await within(row).findByText(m.sessionCurrent())).toBeVisible();

    await userEvent.click(within(row).getByRole("checkbox"));

    await expect(canvas.getByText(m.dataTableSelected({ count: 1 }))).toBeVisible();
    await expect(canvas.queryByRole("button", { name: m.sessionEnd() })).toBeNull();
  },
});

// A long user agent is cut short in its row, and a card shows the whole of it on hover.
export const LongUserAgent = meta.story({
  beforeEach: () => {
    stored = [sessions[1]];
  },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "40rem", maxInlineSize: "100%" }}>
        <Story />
      </div>
    ),
  ],
  play: async ({ canvas, canvasElement, userEvent }) => {
    const [row] = await shownRows(canvas);
    const name = within(row).getByText(phoneAgent);
    await expect(name.scrollWidth).toBeGreaterThan(name.clientWidth);
    // React Aria opens a preview on hover only while the pointer is the user's last input.
    await userEvent.click(canvasElement);

    await userEvent.hover(within(row).getByRole("button", { name: /iPhone/ }));

    const card = await screen.findByRole(
      "dialog",
      { name: m.sessionUserAgent() },
      { timeout: 2000 },
    );
    await waitFor(async () => {
      await expect(within(card).getByText(phoneAgent)).toBeVisible();
    });
  },
});

// An identity without sessions, or whose sessions the user may not read: the API answers both alike.
export const Empty = meta.story({
  beforeEach: () => {
    stored = [];
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.sessionsEmpty())).toBeVisible();
  },
});

// The user ends a session from its row's menu, after a confirmation: a toast says so, and the row
// leaves.
export const EndSession = meta.story({
  play: async ({ canvas, userEvent }) => {
    const rows = await shownRows(canvas);
    await within(rows[0]).findByText(m.sessionCurrent());
    await userEvent.pointer({ keys: "[MouseRight]", target: rows[1] });
    await userEvent.click(await screen.findByRole("menuitem", { name: m.sessionEnd() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.sessionsEndTitle({ count: 1 }),
    });
    // The dialog fades in.
    await waitFor(async () => {
      await expect(within(dialog).getByText(m.sessionsEndDescription())).toBeVisible();
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.sessionEnd() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.sessionsEnded({ count: 1 }) }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(rowIds(await shownRows(canvas))).toEqual([sessions[0].id, sessions[2].id]);
    });
  },
});

// In German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    const [row] = await shownRows(canvas);
    await expect(
      await within(row).findByText(m.sessionCurrent({}, { locale: "de" })),
    ).toBeVisible();
  },
});
