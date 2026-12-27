import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { PolicyResponseAllowedActionsItem } from "@/api/gen/client/model/policyResponseAllowedActionsItem.ts";
import { getListPoliciesMockHandler } from "@/api/gen/client/policies/policies.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";
import { createTestClients } from "@/test/clients.ts";
import { codeEditorHintTexts, codeEditorText } from "@/test/code-editor.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PatchPolicyRequest } from "@/api/gen/client/model/patchPolicyRequest.ts";
import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const hour = 60 * 60 * 1000;

const source = `permit (principal, action, resource)
when { principal in Group::"00000000-0000-4000-8000-000000000301" };`;

// Every action on a policy: the actor may do everything to admins.
const allowedActions = Object.values(PolicyResponseAllowedActionsItem);

// admins, which pkgsilo created and the signed-in identity changed last; auditors, which the
// actor may only read; and a policy of which the actor reads only the id and a creator that it
// can't read, not its source.
const admins: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000101",
  name: "admins",
  source,
  createdBy: PKGSILO_ID,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: testIdentity.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
  allowedActions,
};
const auditors: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000102",
  name: "auditors",
  source: "forbid (principal, action, resource);",
  createdBy: testIdentity.id,
  allowedActions: [],
};
const hidden: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000103",
  createdBy: "00000000-0000-4000-8000-000000000099",
};

// The policies that the API has: all three at the start of each test, without the ones that a delete
// removed, so that the list's refetch after it lists what's left.
let stored: Array<PolicyResponse> = [];

// The API's lists: the policies, and the identities that resolve who created and changed them.
function lists() {
  return [
    getListPoliciesMockHandler(() => ({
      data: stored,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    })),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers with a problem of this status and type.
function problem(status: number, type: string, title: string) {
  return HttpResponse.json(
    { type, title, status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers with the API's 422 for a source that isn't a valid policy, for this reason.
function invalidPolicy(reason: string) {
  return HttpResponse.json(
    {
      type: "https://pkgsilo/problems/invalid-policy",
      title: "Invalid policy",
      status: 422,
      detail: `The policy is invalid: ${reason}`,
    },
    { status: 422, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers a patch with the patched policy, which the API keeps, so that the list's refetch after a
// change of a source lists it, and records the bodies of the requests.
function patchPolicy(bodies: Array<PatchPolicyRequest>) {
  return http.patch("/api/v1/policies/:id", async ({ params, request }) => {
    const body = (await request.json()) as PatchPolicyRequest;
    bodies.push(body);
    stored = stored.map((policy) => (policy.id === params.id ? { ...policy, ...body } : policy));
    return HttpResponse.json({ data: stored.find(({ id }) => id === params.id) });
  });
}

// Opens the inline field with this label, replaces its value and presses Enter.
async function edit(user: ReturnType<typeof userEvent.setup>, label: string, value: string) {
  await user.click(screen.getByRole("button", { name: m.inlineEditLabel({ label }) }));
  const input = screen.getByRole("textbox", { name: label });
  await user.clear(input);
  await user.type(input, `${value}{Enter}`);
}

// The editor with the policy's source, which is read-only until the user picks Edit.
function getSource() {
  return screen.getByRole("textbox", { name: m.policySource() });
}

// Opens the source's edit mode and returns the editor.
async function editSource(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: m.policySourceEdit() }));
  return getSource();
}

// Replaces the text of the focused editor. user.keyboard reads braces and brackets as keys, so it
// pastes the Cedar as it is.
async function replaceSource(user: ReturnType<typeof userEvent.setup>, value: string) {
  await user.keyboard("{Control>}a{/Control}");
  await user.paste(value);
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
  await user.click(screen.getByRole("button", { name: m.policyActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.policyDelete() }));
  return screen.findByRole("alertdialog", { name: m.policyDeleteTitle({ name }) });
}

describe("/policies/$id", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = [admins, auditors, hidden];
  });

  it("shows the policy's name as the title, and its properties", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/policies/${admins.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "admins" })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.policies() })).toHaveAttribute(
      "href",
      "/policies",
    );
    expect(within(breadcrumbs).getByText("admins")).toHaveAttribute("aria-current", "page");

    // pkgsilo created it: named, but no link.
    expect(property(m.policyCreatedBy())).toHaveTextContent("pkgsilo");
    expect(within(property(m.policyCreatedBy())).queryByRole("link")).not.toBeInTheDocument();
    expect(within(property(m.policyCreatedAt())).getByRole("img")).toHaveTextContent("2 days ago");
    expect(
      within(property(m.policyUpdatedBy())).getByRole("link", { name: testIdentity.displayName }),
    ).toHaveAttribute("href", `/identities/${testIdentity.id}`);
    expect(within(property(m.policyUpdatedAt())).getByRole("img")).toHaveTextContent("3 hours ago");

    // The source as written, line breaks included.
    const section = screen.getByRole("region", { name: m.policySource() });
    expect(within(section).getByRole("heading", { level: 2 })).toHaveTextContent(m.policySource());
    const editor = within(section).getByRole("textbox", { name: m.policySource() });
    expect(editor).toHaveAttribute("aria-readonly", "true");
    expect(codeEditorText(editor)).toBe(source);
  });

  it("shows the source before the names of its objects, and the names once they have loaded", async () => {
    let answer = () => {};
    const isAnswered = new Promise<void>((resolve) => {
      answer = resolve;
    });
    server.use(
      ...signedIn(),
      ...lists(),
      http.get("/api/v1/groups", async () => {
        await isAnswered;
        return HttpResponse.json({
          data: [{ id: "00000000-0000-4000-8000-000000000301", name: "Builders" }],
          pagination: { offset: 0, limit: 100, nextOffset: null },
        });
      }),
    );
    renderRoute(`/policies/${admins.id}`);

    const editor = await screen.findByRole("textbox", { name: m.policySource() });
    expect(codeEditorText(editor)).toBe(source);
    expect(codeEditorHintTexts(editor)).toEqual([]);

    answer();
    await waitFor(() => {
      expect(codeEditorHintTexts(editor)).toEqual(["Builders"]);
    });
    expect(codeEditorText(editor)).toBe(source);
  });

  it("falls back to the id and hides the fields it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/policies/${hidden.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: hidden.id })).toBeInTheDocument();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.policyCreatedBy(),
    ]);
    expect(property(m.policyCreatedBy())).toHaveTextContent(m.identityUnknown());
    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.policyName() }) }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.policyActions() })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: m.policySource() })).not.toBeInTheDocument();
  });

  it("shows the page that doesn't exist for an unknown id", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies/00000000-0000-4000-8000-000000000042");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("links the breadcrumb to the list only where the actor may open it", async () => {
    server.use(...signedIn(), ...lists());
    server.use(permissions([]));
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).queryByRole("link", { name: m.policies() })).not.toBeInTheDocument();
    expect(within(breadcrumbs).getByText(m.policies())).toBeInTheDocument();
  });

  it("renames the policy", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(...signedIn(), ...lists(), patchPolicy(bodies));
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "release admins");

    expect(
      await screen.findByRole("heading", { level: 1, name: "release admins" }),
    ).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByText("release admins")).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "release admins" }]);
  });

  it("keeps an invalid name in edit mode without saving it", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(...signedIn(), ...lists(), patchPolicy(bodies));
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "   ");

    expect(screen.getByRole("alert")).toHaveTextContent(m.policyNameRequired());
    expect(screen.getByRole("textbox", { name: m.policyName() })).toBeInvalid();
    expect(bodies).toEqual([]);
  });

  it("shows a taken name on the field, which stays in edit mode", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () =>
        problem(409, "https://pkgsilo/problems/policy-name-taken", "Policy name taken"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "auditors");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.policyNameTaken());
    expect(screen.getByRole("textbox", { name: m.policyName() })).toHaveValue("auditors");
  });

  it("shows a name that the API rejects on the field", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () =>
        problem(422, "https://pkgsilo/problems/invalid-body", "Invalid body"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "release admins");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.policyNameInvalid());
    expect(screen.getByRole("textbox", { name: m.policyName() })).toBeInTheDocument();
  });

  it("says to fix the source first when the API rejects a rename over the stored source", async () => {
    const reason = 'the group "00000000-0000-4000-8000-000000000301" does not exist';
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () => invalidPolicy(reason)),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "owners");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.policyNameSourceInvalidReason({ reason }),
    );
    expect(screen.getByRole("textbox", { name: m.policyName() })).toHaveValue("owners");
  });

  it("reverts a forbidden change and says so in a toast", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () =>
        problem(403, "https://pkgsilo/problems/fields-denied", "Fields denied"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await edit(user, m.policyName(), "release admins");

    expect(await screen.findByText(m.policySaveForbidden())).toBeInTheDocument();
    expect(await screen.findByRole("heading", { level: 1, name: "admins" })).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: m.policyName() })).not.toBeInTheDocument();
  });

  it("shows the name as plain text and no menu where the actor may only read the policy", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/policies/${auditors.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "auditors" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.policyName() }) }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.policyActions() })).not.toBeInTheDocument();
    // The source is there to read.
    expect(codeEditorText(getSource())).toBe("forbid (principal, action, resource);");
  });

  it("edits the source and saves only it", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(...signedIn(), ...lists(), patchPolicy(bodies));
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const editor = await editSource(user);
    expect(editor).toHaveFocus();
    expect(editor).not.toHaveAttribute("aria-readonly");
    expect(codeEditorText(editor)).toBe(source);
    await replaceSource(user, "forbid (principal, action, resource);");
    await user.click(screen.getByRole("button", { name: m.policySourceSave() }));

    // Edit is back once the edit mode has ended.
    expect(await screen.findByRole("button", { name: m.policySourceEdit() })).toHaveFocus();
    expect(getSource()).toHaveAttribute("aria-readonly", "true");
    expect(codeEditorText(getSource())).toBe("forbid (principal, action, resource);");
    expect(bodies).toEqual([{ source: "forbid (principal, action, resource);" }]);
  });

  it("shows why the API rejects a source under the editor, which keeps the draft", async () => {
    const reason = "failed to parse policy set: unexpected token `permitt`";
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () => invalidPolicy(reason)),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const editor = await editSource(user);
    await replaceSource(user, "permitt (principal, action, resource);");
    await user.click(screen.getByRole("button", { name: m.policySourceSave() }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.policySourceInvalidReason({ reason }),
    );
    expect(editor).toBeInvalid();
    expect(editor).toHaveAccessibleDescription(m.policySourceInvalidReason({ reason }));
    expect(codeEditorText(editor)).toBe("permitt (principal, action, resource);");
  });

  it("keeps the draft when the save is denied, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/policies/:id", () =>
        problem(403, "https://pkgsilo/problems/fields-denied", "Fields denied"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const editor = await editSource(user);
    await replaceSource(user, `${source}\nforbid (principal, action, resource);`);
    await user.click(screen.getByRole("button", { name: m.policySourceSave() }));

    expect(await screen.findByText(m.policySaveForbidden())).toBeInTheDocument();
    expect(codeEditorText(editor)).toBe(`${source}\nforbid (principal, action, resource);`);
  });

  it("discards the draft on Cancel without saving", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(...signedIn(), ...lists(), patchPolicy(bodies));
    const user = userEvent.setup();
    renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    await editSource(user);
    await replaceSource(user, "permit");
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(getSource()).toHaveAttribute("aria-readonly", "true");
    expect(codeEditorText(getSource())).toBe(source);
    expect(bodies).toEqual([]);
  });

  it("doesn't undo a change that someone else saved before Edit", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const clients = createTestClients();
    renderRoute(`/policies/${admins.id}`, clients);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    expect(codeEditorText(getSource())).toBe(source);
    const changed = "forbid (principal, action, resource);";
    stored = [{ ...admins, source: changed }, auditors, hidden];
    // As when the tab gets the focus again.
    await clients.queryClient.refetchQueries();
    await waitFor(() => {
      expect(codeEditorText(getSource())).toBe(changed);
    });

    const editor = await editSource(user);
    await user.keyboard("{Control>}z{/Control}");

    expect(codeEditorText(editor)).toBe(changed);
  });

  it("offers no Edit where the actor may not change the source", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/policies/${auditors.id}`);

    await screen.findByRole("heading", { level: 1, name: "auditors" });
    expect(getSource()).toHaveAttribute("aria-readonly", "true");
    expect(screen.queryByRole("button", { name: m.policySourceEdit() })).not.toBeInTheDocument();
  });

  it("deletes the policy from its menu and goes to the list", async () => {
    const requested: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/policies/:id", ({ params }) => {
        requested.push(String(params.id));
        stored = stored.filter(({ id }) => id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const dialog = await openDelete(user, "admins");
    await user.click(within(dialog).getByRole("button", { name: m.policyDelete() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.policies() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/policies");
    expect(screen.getByText(m.policyDeleted({ name: "admins" }))).toBeInTheDocument();
    expect(requested).toEqual([admins.id]);
  });

  it("keeps the page and its dialog when the delete fails, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/policies/:id", () => problem(403, "about:blank", "Forbidden")),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/policies/${admins.id}`);

    await screen.findByRole("heading", { level: 1, name: "admins" });
    const dialog = await openDelete(user, "admins");
    await user.click(within(dialog).getByRole("button", { name: m.policyDelete() }));

    expect(await screen.findByText(m.policiesDeleteForbidden({ count: 1 }))).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/policies/${admins.id}`);
    // The dialog stays, so that the user can try again; Cancel goes back to the page.
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(() => {
      // The toast is an alertdialog too.
      expect(
        screen.queryByRole("alertdialog", { name: m.policyDeleteTitle({ name: "admins" }) }),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByRole("heading", { level: 1, name: "admins" })).toBeInTheDocument();
  });
});
