import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import {
  getGetIdentityMockHandler,
  getListIdentitiesMockHandler,
} from "@/api/gen/client/identities/identities.msw.ts";
import { IdentityResponseAllowedActionsItem } from "@/api/gen/client/model/identityResponseAllowedActionsItem.ts";
import { createClients } from "@/app/clients.ts";
import { toastQueue } from "@/components/ui/toast";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";
import { createTestClients } from "@/test/clients.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, signedOut, testIdentity } from "@/test/session.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { PatchIdentityRequest } from "@/api/gen/client/model/patchIdentityRequest.ts";
import type { SetPasswordRequest } from "@/api/gen/client/model/setPasswordRequest.ts";

const hour = 60 * 60 * 1000;

// Every action on an identity: the actor may do everything to ada and grace.
const allowedActions = Object.values(IdentityResponseAllowedActionsItem);

// The signed-in identity, which pkgsilo created and grace changed last; grace, without a display
// name, whom ada created; and an identity of which the actor reads only the id and a creator that
// it can't read.
const ada: IdentityResponse = {
  ...testIdentity,
  createdBy: PKGSILO_ID,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: "00000000-0000-4000-8000-000000000003",
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
  allowedActions,
};
const grace: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  createdBy: testIdentity.id,
  allowedActions,
};
const hidden: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000004",
  createdBy: "00000000-0000-4000-8000-000000000099",
};

function listIdentities(identities: Array<IdentityResponse> = [ada, grace, hidden]) {
  return getListIdentitiesMockHandler({
    data: identities,
    pagination: { offset: 0, limit: 100, nextOffset: null },
  });
}

// Answers a patch with the patched identity and records the bodies of the requests.
function patchIdentity(bodies: Array<PatchIdentityRequest>) {
  return http.patch("/api/v1/identities/:id", async ({ request }) => {
    const body = (await request.json()) as PatchIdentityRequest;
    bodies.push(body);
    return HttpResponse.json({ data: { ...ada, ...body } });
  });
}

// Answers a patch with a problem of this status and type.
function patchProblem(status: number, type: string, title: string) {
  return http.patch("/api/v1/identities/:id", () =>
    HttpResponse.json(
      { type, title, status },
      { status, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

// Answers the password of every identity: one set at setAt, with every action allowed, or, with
// null, none, as the API answers an identity without one.
function getPassword(setAt: string | null) {
  return http.get("/api/v1/identities/:id/password", () =>
    setAt === null
      ? HttpResponse.json(
          {
            type: "https://pkgsilo/problems/password-not-found",
            title: "Password not found",
            status: 404,
          },
          { status: 404, headers: { "Content-Type": "application/problem+json" } },
        )
      : HttpResponse.json({
          data: { setAt, allowedActions: ["password:reset", "password:change", "password:delete"] },
        }),
  );
}

// Answers with a problem of this status and type.
function problem(status: number, type: string, title: string, extra?: object) {
  return HttpResponse.json(
    { type, title, status, ...extra },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers a set of a password with the new one, records the requests' identities and bodies, and,
// with endsSession, ends the signed-in identity's session, as the API does when it sets its
// password.
function setPassword(
  requests: Array<{ id: string; body: SetPasswordRequest }>,
  { endsSession = false } = {},
) {
  return http.put("/api/v1/identities/:id/password", async ({ params, request }) => {
    requests.push({ id: String(params.id), body: (await request.json()) as SetPasswordRequest });
    if (endsSession) {
      server.use(signedOut());
    }
    return HttpResponse.json({
      data: { setAt: new Date().toISOString(), allowedActions: ["password:change"] },
    });
  });
}

// Opens the page's ⋯ menu, picks the password's item with this label and fills the dialog that it
// opens: the current password where it asks for it, the new one and its confirmation.
async function setPasswordFromMenu(
  user: ReturnType<typeof userEvent.setup>,
  item: string,
  { current, next }: { current?: string; next: string },
) {
  await user.click(screen.getByRole("button", { name: m.identityActions() }));
  await user.click(await screen.findByRole("menuitem", { name: item }));
  const dialog = await screen.findByRole("dialog");
  if (current !== undefined) {
    await user.type(within(dialog).getByLabelText(m.passwordCurrent()), current);
  }
  await user.type(within(dialog).getByLabelText(m.passwordNew()), next);
  await user.type(within(dialog).getByLabelText(m.passwordConfirm()), next);
  return dialog;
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

// The identity page loads the API keys, sessions and groups of its tabs too; these tests don't look at them.
function emptyTabs() {
  const empty = () =>
    HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } });
  return [
    http.get("/api/v1/groups", empty),
    http.get("/api/v1/identities/:id/api-keys", empty),
    http.get("/api/v1/identities/:id/sessions", empty),
  ];
}

describe("/identities/$id", () => {
  beforeEach(() => {
    toastQueue.clear();
    server.use(...emptyTabs());
  });

  it("shows the identity's name as the title, and its properties", async () => {
    server.use(...signedIn(), listIdentities());
    renderRoute(`/identities/${ada.id}`);

    expect(
      await screen.findByRole("heading", { level: 1, name: testIdentity.displayName }),
    ).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.identities() })).toHaveAttribute(
      "href",
      "/identities",
    );
    expect(within(breadcrumbs).getByText(testIdentity.displayName)).toHaveAttribute(
      "aria-current",
      "page",
    );

    expect(property(m.username())).toHaveTextContent(testIdentity.username);
    // pkgsilo created it: named, but no link.
    expect(property(m.identityCreatedBy())).toHaveTextContent("pkgsilo");
    expect(within(property(m.identityCreatedBy())).queryByRole("link")).not.toBeInTheDocument();
    expect(within(property(m.identityCreatedAt())).getByRole("img")).toHaveTextContent(
      "2 days ago",
    );
    // grace changed it last: a link to her page, by her username, since she has no display name.
    expect(
      within(property(m.identityUpdatedBy())).getByRole("link", { name: "grace" }),
    ).toHaveAttribute("href", `/identities/${grace.id}`);
    expect(within(property(m.identityUpdatedAt())).getByRole("img")).toHaveTextContent(
      "3 hours ago",
    );
  });

  it("hides the fields it can't read and names an unknown creator", async () => {
    server.use(...signedIn(), listIdentities());
    renderRoute(`/identities/${hidden.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: hidden.id })).toBeInTheDocument();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.identityCreatedBy(),
    ]);
    expect(property(m.identityCreatedBy())).toHaveTextContent(m.identityUnknown());
    expect(within(property(m.identityCreatedBy())).queryByRole("link")).not.toBeInTheDocument();
  });

  it("shows since when the identity's password is set", async () => {
    server.use(...signedIn(), listIdentities(), getPassword(ada.updatedAt ?? ""));
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(property(m.identityPassword())).toHaveTextContent(m.identityPasswordSet());
    expect(within(property(m.identityPassword())).getByRole("img")).toHaveTextContent(
      "3 hours ago",
    );
  });

  it("shows an identity without a password", async () => {
    server.use(...signedIn(), listIdentities(), getPassword(null));
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(property(m.identityPassword())).toHaveTextContent(m.identityPasswordNotSet());
  });

  it("shows the page without the password's row when the password fails to load", async () => {
    server.use(
      ...signedIn(),
      listIdentities(),
      http.get("/api/v1/identities/:id/password", () =>
        HttpResponse.json(
          { type: "about:blank", title: "Internal Server Error", status: 500 },
          { status: 500, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(property(m.username())).toHaveTextContent(testIdentity.username);
    expect(screen.queryByText(m.identityPassword())).not.toBeInTheDocument();
  });

  it("doesn't wait for the retries of a password or API keys that fail to load", async () => {
    const failed = () => problem(500, "about:blank", "Internal Server Error");
    server.use(
      ...signedIn(),
      listIdentities(),
      http.get("/api/v1/identities/:id/password", failed),
      http.get("/api/v1/identities/:id/api-keys", failed),
    );
    // The app's own clients, which retry an error three times, over 7 seconds: longer than
    // findBy waits.
    const clients = createClients();
    renderRoute(`/identities/${ada.id}`, clients);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(screen.queryByText(m.identityPassword())).not.toBeInTheDocument();
    expect(screen.getByRole("tab", { name: m.apiKeys() })).toBeInTheDocument();
    // The page's own retries end with the test.
    await clients.queryClient.cancelQueries();
  });

  it("falls back to the username as the title", async () => {
    server.use(...signedIn(), listIdentities());
    renderRoute(`/identities/${grace.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "grace" })).toBeInTheDocument();
  });

  it("follows a reference to another identity's page", async () => {
    server.use(...signedIn(), listIdentities());
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    await user.click(
      within(property(m.identityCreatedBy())).getByRole("link", {
        name: testIdentity.displayName,
      }),
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: testIdentity.displayName }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/identities/${ada.id}`);
  });

  it("shows the page that doesn't exist for an unknown id", async () => {
    server.use(...signedIn(), listIdentities());
    renderRoute("/identities/00000000-0000-4000-8000-000000000042");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("shows the page that doesn't exist for an identity that the API no longer finds", async () => {
    // grace is gone since the list loaded, which still holds her.
    server.use(...signedIn(), listIdentities());
    server.use(
      http.get("/api/v1/identities/me/permissions", ({ request }) =>
        new URL(request.url).searchParams.get("owner") === grace.id
          ? problem(404, "https://pkgsilo/problems/identity-not-found", "Identity not found")
          : undefined,
      ),
    );
    renderRoute(`/identities/${grace.id}`);

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("saves the display name and the username, each on its own", async () => {
    const bodies: Array<PatchIdentityRequest> = [];
    server.use(...signedIn(), listIdentities(), patchIdentity(bodies));
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    await edit(user, m.identityDisplayName(), "Ada King");

    expect(await screen.findByRole("heading", { level: 1, name: "Ada King" })).toBeInTheDocument();
    // The breadcrumbs read the collection, as the list does: they show the change too.
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByText("Ada King")).toBeInTheDocument();

    await edit(user, m.username(), "ada.king");

    await waitFor(() => {
      expect(property(m.username())).toHaveTextContent("ada.king");
    });
    expect(bodies).toEqual([{ displayName: "Ada King" }, { username: "ada.king" }]);
  });

  it("renames the signed-in identity in the account menu too", async () => {
    server.use(...signedIn(), listIdentities(), patchIdentity([]));
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(
      await screen.findByRole("button", { name: testIdentity.displayName }),
    ).toBeInTheDocument();
    server.use(getGetIdentityMockHandler({ data: { ...testIdentity, displayName: "Ada King" } }));
    await edit(user, m.identityDisplayName(), "Ada King");

    expect(await screen.findByRole("button", { name: "Ada King" })).toBeInTheDocument();
  });

  it("keeps an invalid username in edit mode without saving it", async () => {
    const bodies: Array<PatchIdentityRequest> = [];
    server.use(...signedIn(), listIdentities(), patchIdentity(bodies));
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    await edit(user, m.username(), "Ada");

    expect(screen.getByRole("alert")).toHaveTextContent(m.identityUsernameInvalid());
    expect(screen.getByRole("textbox", { name: m.username() })).toBeInvalid();
    expect(bodies).toEqual([]);
  });

  it("shows a taken username on the field, which stays in edit mode", async () => {
    server.use(
      ...signedIn(),
      listIdentities(),
      patchProblem(409, "https://pkgsilo/problems/username-taken", "Username taken"),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    await edit(user, m.username(), "grace");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.identityUsernameTaken());
    expect(screen.getByRole("textbox", { name: m.username() })).toHaveValue("grace");
  });

  it("reverts a forbidden change and says so in a toast", async () => {
    server.use(
      ...signedIn(),
      listIdentities(),
      patchProblem(403, "https://pkgsilo/problems/fields-denied", "Fields denied"),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    await edit(user, m.identityDisplayName(), "Ada King");

    expect(await screen.findByText(m.identitySaveForbidden())).toBeInTheDocument();
    expect(
      await screen.findByRole("heading", { level: 1, name: testIdentity.displayName }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("doesn't offer to edit a title that isn't the display name", async () => {
    server.use(...signedIn(), listIdentities());
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.identityDisplayName() }) }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: m.inlineEditLabel({ label: m.username() }) }),
    ).toBeInTheDocument();
  });

  it("takes a change from elsewhere, but not while the user edits the field", async () => {
    server.use(...signedIn(), listIdentities());
    const clients = createTestClients();
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`, clients);
    const collection = clients.dbClient.collection(identitiesCollection);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    // Another tab renamed her: the list's next load brings it.
    server.use(
      getListIdentitiesMockHandler({
        data: [{ ...ada, displayName: "Ada King", username: "ada.king" }, grace, hidden],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
    await user.click(
      screen.getByRole("button", { name: m.inlineEditLabel({ label: m.username() }) }),
    );
    await user.type(screen.getByRole("textbox", { name: m.username() }), "x");
    await collection.utils.refetch();

    expect(await screen.findByRole("heading", { level: 1, name: "Ada King" })).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: m.username() })).toHaveValue(
      `${testIdentity.username}x`,
    );

    await user.keyboard("{Escape}");

    expect(property(m.username())).toHaveTextContent("ada.king");
  });

  it("deletes the identity from its menu and goes to the list", async () => {
    const requested: Array<string> = [];
    server.use(
      ...signedIn(),
      listIdentities(),
      http.delete("/api/v1/identities/:id", ({ params }) => {
        requested.push(String(params.id));
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.identityDeleteTitle({ name: "grace" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.identityDelete() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.identities() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/identities");
    expect(screen.getByText(m.identityDeleted({ name: "grace" }))).toBeInTheDocument();
    expect(requested).toEqual([grace.id]);
  });

  it("keeps the page and its dialog when the delete fails, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      listIdentities(),
      http.delete("/api/v1/identities/:id", () =>
        HttpResponse.json(
          { type: "about:blank", title: "Forbidden", status: 403 },
          { status: 403, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityDelete() }));
    const title = m.identityDeleteTitle({ name: "grace" });
    const dialog = await screen.findByRole("alertdialog", { name: title });
    await user.click(within(dialog).getByRole("button", { name: m.identityDelete() }));

    expect(await screen.findByText(m.identitiesDeleteForbidden({ count: 1 }))).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/identities/${grace.id}`);
    // The dialog stays, so that the user can try again; Cancel goes back to the page.
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(() => {
      // The toast is an alertdialog too.
      expect(screen.queryByRole("alertdialog", { name: title })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("heading", { level: 1, name: "grace" })).toBeInTheDocument();
  });

  it("disables the identity after asking, and enables it at once", async () => {
    const bodies: Array<PatchIdentityRequest> = [];
    const enabled: IdentityResponse = { ...grace, disabled: false, disabledAt: null };
    server.use(
      ...signedIn(),
      listIdentities([ada, enabled]),
      http.patch("/api/v1/identities/:id", async ({ request }) => {
        const body = (await request.json()) as PatchIdentityRequest;
        bodies.push(body);
        const disabledAt =
          body.disabled === true ? new Date(Date.now() - 2 * hour).toISOString() : null;
        return HttpResponse.json({ data: { ...enabled, ...body, disabledAt } });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(screen.queryByText(m.identityDisabled())).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    expect(screen.queryByRole("menuitem", { name: m.identityEnable() })).not.toBeInTheDocument();
    await user.click(await screen.findByRole("menuitem", { name: m.identityDisable() }));
    const title = m.identityDisableTitle({ name: "grace" });
    const dialog = await screen.findByRole("alertdialog", { name: title });
    expect(within(dialog).getByText(m.identityDisableDescription())).toBeInTheDocument();
    expect(bodies).toEqual([]);
    await user.click(within(dialog).getByRole("button", { name: m.identityDisableConfirm() }));

    expect(await screen.findByText(m.identityDisableDone({ name: "grace" }))).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog", { name: title })).not.toBeInTheDocument();
    });
    expect(bodies).toEqual([{ disabled: true }]);
    // The badge and the sidebar's row.
    expect(within(property(m.identityDisabledAt())).getByRole("img")).toHaveTextContent(
      "2 hours ago",
    );
    expect(screen.getAllByText(m.identityDisabled())).toHaveLength(2);

    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityEnable() }));

    expect(await screen.findByText(m.identityEnableDone({ name: "grace" }))).toBeInTheDocument();
    expect(bodies).toEqual([{ disabled: true }, { disabled: false }]);
    expect(screen.queryByText(m.identityDisabled())).not.toBeInTheDocument();
  });

  it("keeps the identity enabled and the dialog open when disabling fails", async () => {
    server.use(
      ...signedIn(),
      listIdentities([ada, { ...grace, disabled: false, disabledAt: null }]),
      patchProblem(500, "about:blank", "Internal Server Error"),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityDisable() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.identityDisableTitle({ name: "grace" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.identityDisableConfirm() }));

    expect(await screen.findByText(m.identityDisableFailed())).toBeInTheDocument();
    expect(dialog).toBeInTheDocument();
    expect(screen.queryByText(m.identityDisabled())).not.toBeInTheDocument();
  });

  it("keeps the identity disabled when enabling is denied", async () => {
    const disabledAt = new Date(Date.now() - 2 * hour).toISOString();
    server.use(
      ...signedIn(),
      listIdentities([ada, { ...grace, disabled: true, disabledAt }]),
      patchProblem(403, "about:blank", "Forbidden"),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityEnable() }));

    expect(await screen.findByText(m.identityEnableForbidden())).toBeInTheDocument();
    expect(screen.getAllByText(m.identityDisabled())).toHaveLength(2);
  });

  it("doesn't offer to delete or disable the signed-in identity", async () => {
    server.use(...signedIn(), listIdentities(), getPassword(ada.updatedAt ?? ""));
    const user = userEvent.setup();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    // The menu holds only the password's item.
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    expect(
      await screen.findByRole("menuitem", { name: m.identityPasswordReset() }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: m.identityDelete() })).not.toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: m.identityDisable() })).not.toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: m.identityEnable() })).not.toBeInTheDocument();
  });

  it("resets another identity's password from its menu, and shows the new one", async () => {
    const requests: Array<{ id: string; body: SetPasswordRequest }> = [];
    let loads = 0;
    server.use(
      ...signedIn(),
      listIdentities(),
      http.get("/api/v1/identities/:id/password", () => {
        loads += 1;
        return HttpResponse.json({
          data: {
            setAt: new Date(Date.now() - (loads === 1 ? 48 : 0) * hour).toISOString(),
            allowedActions: ["password:reset", "password:change", "password:delete"],
          },
        });
      }),
      setPassword(requests),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(screen.queryByRole("menuitem", { name: m.identityPasswordChange() })).toBeNull();
    const dialog = await setPasswordFromMenu(user, m.identityPasswordReset(), {
      next: "new secret",
    });
    expect(within(dialog).queryByLabelText(m.passwordCurrent())).not.toBeInTheDocument();
    expect(within(dialog).getByText(m.passwordResetSignsOut({ name: "grace" }))).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: m.passwordReset() }));

    expect(await screen.findByText(m.passwordResetDone({ name: "grace" }))).toBeInTheDocument();
    expect(requests).toEqual([{ id: grace.id, body: { newPassword: "new secret" } }]);
    await waitFor(() => {
      expect(within(property(m.identityPassword())).getByRole("img")).toHaveTextContent("now");
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/identities/${grace.id}`);
  });

  it("offers to change the password once a reset turns out to need the current one", async () => {
    const policies = { canReset: true };
    server.use(
      ...signedIn(),
      listIdentities(),
      http.get("/api/v1/identities/:id/password", () =>
        HttpResponse.json({
          data: {
            setAt: new Date(Date.now() - hour).toISOString(),
            allowedActions: policies.canReset
              ? ["password:reset", "password:change"]
              : ["password:change"],
          },
        }),
      ),
      http.put("/api/v1/identities/:id/password", () =>
        problem(422, "https://pkgsilo/problems/invalid-body", "Invalid body", {
          errors: [{ pointer: "#/currentPassword", detail: "is required to change the password" }],
        }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    const dialog = await setPasswordFromMenu(user, m.identityPasswordReset(), {
      next: "new secret",
    });
    // Meanwhile, the policies have changed: the actor may only change grace's password.
    policies.canReset = false;
    await user.click(within(dialog).getByRole("button", { name: m.passwordReset() }));

    expect(await screen.findByText(m.passwordResetForbidden())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    expect(
      await screen.findByRole("menuitem", { name: m.identityPasswordChange() }),
    ).toBeInTheDocument();
  });

  it("signs out with a notice once the signed-in identity has reset its own password", async () => {
    const requests: Array<{ id: string; body: SetPasswordRequest }> = [];
    server.use(
      ...signedIn(),
      listIdentities(),
      getPassword(ada.updatedAt ?? ""),
      setPassword(requests, { endsSession: true }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    const dialog = await setPasswordFromMenu(user, m.identityPasswordReset(), {
      next: "new secret",
    });
    // The signed-in identity gets no warning about signing another out.
    expect(
      within(dialog).queryByText(m.passwordResetSignsOut({ name: testIdentity.displayName })),
    ).toBeNull();
    await user.click(within(dialog).getByRole("button", { name: m.passwordReset() }));

    expect(await screen.findByRole("status")).toHaveTextContent(m.signInPasswordChanged());
    expect(router.state.location.pathname).toBe("/signin");
    expect(requests).toEqual([{ id: ada.id, body: { newPassword: "new secret" } }]);
  });
});

// The pages of an actor that may do less than everything: the permissions list and each identity's
// allowedActions, as the API answers them for that actor.
describe("/identities/$id with fewer permissions", () => {
  beforeEach(() => {
    toastQueue.clear();
    server.use(...emptyTabs());
  });

  // An actor that may only read: no identity allows it anything.
  function signedInAsReader() {
    server.use(
      ...signedIn(),
      listIdentities([{ ...ada, allowedActions: [] }, { ...grace, allowedActions: [] }, hidden]),
    );
    server.use(permissions(["identity:read"]));
  }

  // The permissions of an actor that may edit only its own identity's fields.
  const selfActions = ["identity:read", "identity:update:username", "identity:update:displayName"];

  // An actor that may edit only its own identity's fields.
  function signedInAsSelf() {
    server.use(
      ...signedIn(),
      listIdentities([
        { ...ada, allowedActions: ["identity:update:username", "identity:update:displayName"] },
        { ...grace, allowedActions: [] },
        hidden,
      ]),
    );
    server.use(permissions(selfActions));
  }

  function editButton(label: string) {
    return screen.queryByRole("button", { name: m.inlineEditLabel({ label }) });
  }

  it("hides the password's row without password:read, and doesn't load it", async () => {
    const requests: Array<string> = [];
    server.use(...signedIn(), listIdentities());
    server.use(
      permissions(["identity:read", "password:reset"]),
      http.get("/api/v1/identities/:id/password", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json({ data: { setAt: new Date().toISOString() } });
      }),
    );
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(property(m.username())).toHaveTextContent(testIdentity.username);
    expect(screen.queryByText(m.identityPassword())).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("shows a reader the fields as plain text, without the menu", async () => {
    signedInAsReader();
    renderRoute(`/identities/${ada.id}`);

    expect(
      await screen.findByRole("heading", { level: 1, name: testIdentity.displayName }),
    ).toBeInTheDocument();
    expect(property(m.username())).toHaveTextContent(testIdentity.username);
    expect(editButton(m.identityDisplayName())).not.toBeInTheDocument();
    expect(editButton(m.username())).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
  });

  it("lets a reader see another identity, without deleting it", async () => {
    signedInAsReader();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(editButton(m.username())).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
  });

  it("lets self edit its own fields, but not delete itself", async () => {
    signedInAsSelf();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(editButton(m.identityDisplayName())).toBeInTheDocument();
    expect(editButton(m.username())).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
  });

  it("lets self change its own password with the current one, then signs it out", async () => {
    const requests: Array<{ id: string; body: SetPasswordRequest }> = [];
    signedInAsSelf();
    server.use(
      http.get("/api/v1/identities/:id/password", () =>
        HttpResponse.json({
          data: { setAt: new Date().toISOString(), allowedActions: ["password:change"] },
        }),
      ),
      setPassword(requests, { endsSession: true }),
    );
    server.use(permissions([...selfActions, "password:read", "password:change"]));
    const user = userEvent.setup();
    const { router } = renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    expect(screen.queryByRole("menuitem", { name: m.identityPasswordReset() })).toBeNull();
    await user.keyboard("{Escape}");
    const dialog = await setPasswordFromMenu(user, m.identityPasswordChange(), {
      current: "old secret",
      next: "new secret",
    });
    await user.click(within(dialog).getByRole("button", { name: m.passwordChange() }));

    expect(await screen.findByRole("status")).toHaveTextContent(m.signInPasswordChanged());
    expect(router.state.location.pathname).toBe("/signin");
    expect(requests).toEqual([
      { id: ada.id, body: { newPassword: "new secret", currentPassword: "old secret" } },
    ]);
  });

  it("offers no password item where the actor may neither reset nor change it", async () => {
    signedInAsSelf();
    server.use(
      http.get("/api/v1/identities/:id/password", () =>
        HttpResponse.json({ data: { setAt: new Date().toISOString(), allowedActions: [] } }),
      ),
      permissions([...selfActions, "password:read"]),
    );
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    expect(property(m.identityPassword())).toHaveTextContent(m.identityPasswordSet());
    expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
  });

  it("doesn't let self edit another identity", async () => {
    signedInAsSelf();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(editButton(m.username())).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
  });

  it("names the list in the breadcrumbs without a link where the actor may not open it", async () => {
    server.use(
      ...signedIn(),
      listIdentities([
        { ...ada, allowedActions: ["identity:update:username", "identity:update:displayName"] },
      ]),
    );
    // Policies that grant only the own identity: no identity:read on the list.
    server.use(permissions(["identity:update:username", "identity:update:displayName"]));
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByText(m.identities())).toBeInTheDocument();
    expect(
      within(breadcrumbs).queryByRole("link", { name: m.identities() }),
    ).not.toBeInTheDocument();
  });

  it("links a reader's breadcrumbs to the list", async () => {
    signedInAsReader();
    renderRoute(`/identities/${ada.id}`);

    await screen.findByRole("heading", { level: 1, name: testIdentity.displayName });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.identities() })).toHaveAttribute(
      "href",
      "/identities",
    );
  });

  it("hides Delete once a denied delete has refreshed a stale identity", async () => {
    // The page loaded while grace allowed a delete; the policies have changed since.
    server.use(
      ...signedIn(),
      listIdentities(),
      http.delete("/api/v1/identities/:id", () =>
        HttpResponse.json(
          { type: "about:blank", title: "Forbidden", status: 403 },
          { status: 403, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    server.use(listIdentities([ada, { ...grace, allowedActions: [] }, hidden]));
    await user.click(screen.getByRole("button", { name: m.identityActions() }));
    await user.click(await screen.findByRole("menuitem", { name: m.identityDelete() }));
    const title = m.identityDeleteTitle({ name: "grace" });
    const dialog = await screen.findByRole("alertdialog", { name: title });
    await user.click(within(dialog).getByRole("button", { name: m.identityDelete() }));

    expect(await screen.findByText(m.identitiesDeleteForbidden({ count: 1 }))).toBeInTheDocument();
    // The 403 refetched the list, whose grace no longer allows the delete.
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: m.identityActions() })).not.toBeInTheDocument();
    });
  });
});
