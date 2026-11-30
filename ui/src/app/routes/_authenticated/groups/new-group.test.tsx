import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { groupNameSchema } from "@/features/groups/utils/group-schema.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { CreateGroupRequest } from "@/api/gen/client/model/createGroupRequest.ts";
import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

const created = "00000000-0000-4000-8000-000000000142";

const builders: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000101",
  name: "builders",
  createdBy: testIdentity.id,
};

// The API's lists: the groups, before the create, and after it the created one too; and the
// identities that resolve who created a group.
function lists(groups: Array<GroupResponse> = [builders]) {
  return [
    getListGroupsMockHandler({
      data: groups,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers a create with the created group and records the bodies of the requests.
function createGroup(bodies: Array<CreateGroupRequest>) {
  return http.post("/api/v1/groups", async ({ request }) => {
    const body = (await request.json()) as CreateGroupRequest;
    bodies.push(body);
    // A moment, as the API takes one, so that the pending button shows.
    await delay(20);
    const group = { id: created, ...body, createdBy: testIdentity.id };
    server.use(...lists([builders, group]));
    return HttpResponse.json({ data: group }, { status: 201 });
  });
}

// Answers a create with a problem of this status and type.
function createProblem(status: number, type: string, title: string) {
  return http.post("/api/v1/groups", () =>
    HttpResponse.json(
      { type, title, status },
      { status, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

async function findName() {
  return screen.findByRole("textbox", { name: m.groupName() });
}

describe("/groups/new", () => {
  beforeEach(() => {
    toastQueue.clear();
  });

  it("shows the breadcrumbs, the field and the actions", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/groups/new");

    const name = await findName();
    expect(name).toHaveAttribute("placeholder", m.groupName());
    expect(name).toHaveValue("");
    expect(screen.getByRole("heading", { level: 1, name: m.groupNew() })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.groups() })).toHaveAttribute(
      "href",
      "/groups",
    );
    expect(within(breadcrumbs).getByText(m.groupNew())).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("button", { name: m.groupCreate() })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.cancel() })).toBeInTheDocument();
  });

  it("is a page that doesn't exist without the create of the name", async () => {
    server.use(...signedIn(), ...lists());
    // After signedIn(), whose permissions it replaces.
    server.use(permissions(["group:read"]));
    renderRoute("/groups/new");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: m.groupName() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.groupCreate() })).not.toBeInTheDocument();
    // In the app's frame, with its navigation.
    expect(screen.getByRole("navigation", { name: m.mainNavigation() })).toBeInTheDocument();
  });

  // The first render of the group's page in a worker takes some seconds while task ui:test runs the
  // stories alongside, beyond the default timeouts of 5 seconds for a test and 1 second for a
  // findBy query.
  it("creates the group and replaces the page with its own", { timeout: 15_000 }, async () => {
    const bodies: Array<CreateGroupRequest> = [];
    server.use(...signedIn(), ...lists(), createGroup(bodies));
    const user = userEvent.setup();
    const { router } = renderRoute("/groups/new");

    await user.type(await findName(), "release builders");
    const create = screen.getByRole("button", { name: m.groupCreate() });
    await user.click(create);

    expect(create).toHaveAttribute("data-pending");
    expect(
      await screen.findByRole(
        "heading",
        { level: 1, name: "release builders" },
        { timeout: 10_000 },
      ),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/groups/${created}`);
    expect(screen.getByText(m.groupCreated({ name: "release builders" }))).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "release builders" }]);

    // The create page is gone from the history: Back leads to the page before it.
    router.history.back();
    await waitFor(() => {
      expect(router.state.location.pathname).not.toBe("/groups/new");
    });
  });

  it("submits with Enter in the field", { timeout: 15_000 }, async () => {
    const bodies: Array<CreateGroupRequest> = [];
    server.use(...signedIn(), ...lists(), createGroup(bodies));
    const user = userEvent.setup();
    const { router } = renderRoute("/groups/new");

    await user.type(await findName(), "release builders{Enter}");

    await waitFor(
      () => {
        expect(router.state.location.pathname).toBe(`/groups/${created}`);
      },
      { timeout: 10_000 },
    );
    expect(bodies).toEqual([{ name: "release builders" }]);
  });

  it("shows the error of an invalid name and creates nothing", async () => {
    const bodies: Array<CreateGroupRequest> = [];
    server.use(...signedIn(), ...lists(), createGroup(bodies));
    const user = userEvent.setup();
    renderRoute("/groups/new");

    const name = await findName();
    await user.type(name, " ");
    await user.click(screen.getByRole("button", { name: m.groupCreate() }));

    expect(screen.getByRole("alert")).toHaveTextContent(
      groupNameSchema.safeParse(" ").error?.issues[0]?.message ?? "",
    );
    expect(name).toBeInvalid();
    expect(screen.getByRole("button", { name: m.groupCreate() })).toBeDisabled();
    expect(bodies).toEqual([]);
  });

  it("shows a taken name on its field, until the user changes it", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(409, "https://pkgsilo/problems/group-name-taken", "Group name taken"),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/groups/new");

    const name = await findName();
    await user.type(name, "builders{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.groupNameTaken());
    expect(name).toBeInvalid();
    expect(name).toHaveValue("builders");
    expect(router.state.location.pathname).toBe("/groups/new");

    await user.type(name, "2");

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.groupCreate() })).toBeEnabled();
  });

  it("keeps the input after a failure, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(403, "https://pkgsilo/problems/forbidden", "Forbidden"),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/groups/new");

    await user.type(await findName(), "release builders{Enter}");

    expect(await screen.findByText(m.groupCreateForbidden())).toBeInTheDocument();
    expect(await findName()).toHaveValue("release builders");
    expect(router.state.location.pathname).toBe("/groups/new");
  });

  it("leads back to the list on Cancel", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const { router } = renderRoute("/groups/new");

    await findName();
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(await screen.findByRole("heading", { level: 1, name: m.groups() })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/groups");
  });

  it("is reached from the list's header and its empty state", async () => {
    server.use(...signedIn(), ...lists([]));
    const user = userEvent.setup();
    const { router } = renderRoute("/groups");

    expect(await screen.findByText(m.groupsEmpty())).toBeInTheDocument();
    // The header's button, then the empty state's.
    const newGroup = (index: number) =>
      screen.getAllByRole("button", { name: m.groupNew() })[index] ?? document.body;
    expect(screen.getAllByRole("button", { name: m.groupNew() })).toHaveLength(2);

    await user.click(newGroup(1));
    expect(await findName()).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/groups/new");

    await user.click(screen.getByRole("button", { name: m.cancel() }));
    await screen.findByText(m.groupsEmpty());
    await user.click(newGroup(0));
    expect(await findName()).toBeInTheDocument();
  });
});
