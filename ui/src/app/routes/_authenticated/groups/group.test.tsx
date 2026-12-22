import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import { toastQueue } from "@/components/ui/toast";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { PatchGroupRequest } from "@/api/gen/client/model/patchGroupRequest.ts";

const hour = 60 * 60 * 1000;

// Every action on a group: the actor may do everything to builders.
const allowedActions = Object.values(GroupResponseAllowedActionsItem);

// builders, which pkgsilo created and the signed-in identity changed last; readers, which the
// actor may only read; and a group of which the actor reads only the id and a creator that it can't
// read.
const builders: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000101",
  name: "builders",
  createdBy: PKGSILO_ID,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: testIdentity.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
  allowedActions,
};
const readers: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000102",
  name: "readers",
  createdBy: testIdentity.id,
  allowedActions: [],
};
const hidden: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000103",
  createdBy: "00000000-0000-4000-8000-000000000099",
};

// The groups that the API has: all three at the start of each test, without the ones that a delete
// removed, so that the list's refetch after it lists what's left.
let stored: Array<GroupResponse> = [];

// The API's lists: the groups, the identities that resolve who created and changed them, and the
// members of every group, which the page's tab shows: none.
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
    http.get("/api/v1/groups/:id/members", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
  ];
}

// Answers with a problem of this status and type.
function problem(status: number, type: string, title: string) {
  return HttpResponse.json(
    { type, title, status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers a patch with the patched group and records the bodies of the requests.
function patchGroup(bodies: Array<PatchGroupRequest>) {
  return http.patch("/api/v1/groups/:id", async ({ params, request }) => {
    const body = (await request.json()) as PatchGroupRequest;
    bodies.push(body);
    const group = stored.find(({ id }) => id === params.id);
    return HttpResponse.json({ data: { ...group, ...body } });
  });
}

// Opens the inline field with this label, replaces its value and presses Enter.
async function edit(user: ReturnType<typeof userEvent.setup>, label: string, value: string) {
  await user.click(screen.getByRole("button", { name: m.inlineEditLabel({ label }) }));
  const input = screen.getByRole("textbox", { name: label });
  await user.clear(input);
  await user.type(input, `${value}{Enter}`);
}

// The value of the sidebar's row with this label.
function property(label: string) {
  const term = screen.getAllByRole("term").find((element) => element.textContent === label);
  const row = term?.parentElement;
  if (row === undefined || row === null) {
    throw new Error(`no row for ${label}`);
  }
  return within(row).getByRole("definition");
}

// Opens the page's ⋯ menu, picks Delete, and returns the dialog that asks first.
async function openDelete(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(screen.getByRole("button", { name: m.groupActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.groupDelete() }));
  return screen.findByRole("alertdialog", { name: m.groupDeleteTitle({ name }) });
}

describe("/groups/$id", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [builders, readers, hidden];
  });

  it("shows the group's name as the title, and its properties", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/groups/${builders.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "builders" })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.groups() })).toHaveAttribute(
      "href",
      "/groups",
    );
    expect(within(breadcrumbs).getByText("builders")).toHaveAttribute("aria-current", "page");

    // pkgsilo created it: named, but no link.
    expect(property(m.groupCreatedBy())).toHaveTextContent("pkgsilo");
    expect(within(property(m.groupCreatedBy())).queryByRole("link")).not.toBeInTheDocument();
    expect(within(property(m.groupCreatedAt())).getByRole("img")).toHaveTextContent("2 days ago");
    expect(
      within(property(m.groupUpdatedBy())).getByRole("link", { name: testIdentity.displayName }),
    ).toHaveAttribute("href", `/identities/${testIdentity.id}`);
    expect(within(property(m.groupUpdatedAt())).getByRole("img")).toHaveTextContent("3 hours ago");
  });

  it("falls back to the id and hides the fields it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/groups/${hidden.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: hidden.id })).toBeInTheDocument();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.groupCreatedBy(),
    ]);
    expect(property(m.groupCreatedBy())).toHaveTextContent(m.identityUnknown());
    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.groupName() }) }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.groupActions() })).not.toBeInTheDocument();
  });

  it("shows the page that doesn't exist for an unknown id", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups/00000000-0000-4000-8000-000000000042");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("links the breadcrumb to the list only where the actor may open it", async () => {
    server.use(...signedIn(), ...lists());
    server.use(permissions([]));
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).queryByRole("link", { name: m.groups() })).not.toBeInTheDocument();
    expect(within(breadcrumbs).getByText(m.groups())).toBeInTheDocument();
  });

  it("renames the group", async () => {
    const bodies: Array<PatchGroupRequest> = [];
    server.use(...signedIn(), ...lists(), patchGroup(bodies));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    await edit(user, m.groupName(), "release builders");

    expect(
      await screen.findByRole("heading", { level: 1, name: "release builders" }),
    ).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByText("release builders")).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "release builders" }]);
  });

  it("keeps an invalid name in edit mode without saving it", async () => {
    const bodies: Array<PatchGroupRequest> = [];
    server.use(...signedIn(), ...lists(), patchGroup(bodies));
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    await edit(user, m.groupName(), "   ");

    expect(screen.getByRole("alert")).toHaveTextContent(m.groupNameRequired());
    expect(screen.getByRole("textbox", { name: m.groupName() })).toBeInvalid();
    expect(bodies).toEqual([]);
  });

  it("shows a taken name on the field, which stays in edit mode", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/groups/:id", () =>
        problem(409, "https://pkgsilo/problems/group-name-taken", "Group name taken"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    await edit(user, m.groupName(), "readers");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.groupNameTaken());
    expect(screen.getByRole("textbox", { name: m.groupName() })).toHaveValue("readers");
  });

  it("shows a name that the API rejects on the field", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/groups/:id", () =>
        problem(422, "https://pkgsilo/problems/invalid-body", "Invalid body"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    await edit(user, m.groupName(), "release builders");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.groupNameInvalid());
    expect(screen.getByRole("textbox", { name: m.groupName() })).toBeInTheDocument();
  });

  it("reverts a forbidden change and says so in a toast", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/groups/:id", () =>
        problem(403, "https://pkgsilo/problems/fields-denied", "Fields denied"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    await edit(user, m.groupName(), "release builders");

    expect(await screen.findByText(m.groupSaveForbidden())).toBeInTheDocument();
    expect(await screen.findByRole("heading", { level: 1, name: "builders" })).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("shows the name as plain text and no menu where the actor may only read the group", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/groups/${readers.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "readers" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.groupName() }) }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.groupActions() })).not.toBeInTheDocument();
  });

  it("deletes the group from its menu and goes to the list", async () => {
    const requested: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/groups/:id", ({ params }) => {
        requested.push(String(params.id));
        stored = stored.filter(({ id }) => id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    const dialog = await openDelete(user, "builders");
    await user.click(within(dialog).getByRole("button", { name: m.groupDelete() }));

    expect(await screen.findByRole("heading", { level: 1, name: m.groups() })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/groups");
    expect(screen.getByText(m.groupDeleted({ name: "builders" }))).toBeInTheDocument();
    expect(requested).toEqual([builders.id]);
  });

  it("keeps the page and its dialog when the delete fails, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/groups/:id", () => problem(403, "about:blank", "Forbidden")),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/groups/${builders.id}`);

    await screen.findByRole("heading", { level: 1, name: "builders" });
    const dialog = await openDelete(user, "builders");
    await user.click(within(dialog).getByRole("button", { name: m.groupDelete() }));

    expect(await screen.findByText(m.groupsDeleteForbidden({ count: 1 }))).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/groups/${builders.id}`);
    // The dialog stays, so that the user can try again; Cancel goes back to the page.
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(() => {
      // The toast is an alertdialog too.
      expect(
        screen.queryByRole("alertdialog", { name: m.groupDeleteTitle({ name: "builders" }) }),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByRole("heading", { level: 1, name: "builders" })).toBeInTheDocument();
  });
});
