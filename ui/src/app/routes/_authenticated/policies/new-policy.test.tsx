import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListGroupsMockHandler } from "@/api/gen/client/groups/groups.msw.ts";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { getListPoliciesMockHandler } from "@/api/gen/client/policies/policies.msw.ts";
import {
  getListRepositoriesMockHandler,
  getListRepositoryDistributionsMockHandler,
} from "@/api/gen/client/repositories/repositories.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { policyNameSchema, policySourceSchema } from "@/features/policies/utils/policy-schema.ts";
import { fillPolicyTemplate } from "@/features/policies/utils/policy-templates.ts";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { CreatePolicyRequest } from "@/api/gen/client/model/createPolicyRequest.ts";
import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const created = "00000000-0000-4000-8000-000000000242";

const source = "permit (principal, action, resource);";

const readers: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000201",
  name: "readers",
  source,
  createdBy: testIdentity.id,
};

// The API's lists: the policies, before the create, and after it the created one too; and the
// identities that resolve who created a policy.
function lists(policies: Array<PolicyResponse> = [readers]) {
  return [
    getListPoliciesMockHandler({
      data: policies,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers a create with the created policy, or with its id alone, as the API answers an actor who
// may create but not read it, and records the bodies of the requests.
function createPolicy(bodies: Array<CreatePolicyRequest>, { idOnly = false } = {}) {
  return http.post("/api/v1/policies", async ({ request }) => {
    const body = (await request.json()) as CreatePolicyRequest;
    bodies.push(body);
    // A moment, as the API takes one, so that the pending button shows.
    await delay(20);
    const policy = idOnly ? { id: created } : { id: created, ...body, createdBy: testIdentity.id };
    server.use(...lists([readers, policy]));
    return HttpResponse.json({ data: policy }, { status: 201 });
  });
}

// Answers a create with a problem of this status and type.
function createProblem(status: number, type: string, title: string, detail?: string) {
  return http.post("/api/v1/policies", () =>
    HttpResponse.json(
      { type, title, status, detail },
      { status, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

const repository = { id: "00000000-0000-4000-8000-000000000401", name: "internal" };

// The Cedar and the name of the template that insertTemplate picks.
const template = fillPolicyTemplate({
  template: "pull",
  principal: { type: "Identity", id: testIdentity.id, name: testIdentity.username },
  repository,
  distributions: ["stable"],
});

// The lists that the template dialog offers, on top of lists().
function templateLists() {
  const pagination = { offset: 0, limit: 100, nextOffset: null };
  return [
    getListGroupsMockHandler({ data: [], pagination }),
    getListRepositoriesMockHandler({
      data: [{ ...repository, allowedActions: ["repository:readDistributions"] }],
      pagination,
    }),
    getListRepositoryDistributionsMockHandler({ data: [{ name: "stable" }], pagination }),
  ];
}

// Opens the template dialog, fills in the pull template and inserts it.
async function insertTemplate(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: m.policyTemplateUse() }));
  const dialog = await screen.findByRole("dialog", { name: m.policyTemplateUse() });
  await user.click(
    within(dialog).getByRole("button", { name: new RegExp(`${m.policyTemplate()}$`) }),
  );
  await user.click(await screen.findByRole("option", { name: m.policyTemplatePull() }));
  await user.type(
    await screen.findByRole("combobox", { name: m.policyTemplatePrincipal() }),
    testIdentity.username,
  );
  await user.click(await screen.findByRole("option", { name: /Ada Lovelace/ }));
  await user.type(
    await screen.findByRole("combobox", { name: m.policyTemplateRepository() }),
    repository.name,
  );
  await user.click(await screen.findByRole("option", { name: repository.name }));
  await user.click(await screen.findByRole("checkbox", { name: "stable" }));
  await user.click(screen.getByRole("button", { name: m.policyTemplateInsert() }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
}

async function findName() {
  return screen.findByRole("textbox", { name: m.policyName() });
}

// The form loads the editor's code lazily, so the editor shows after the name.
async function findSource() {
  return screen.findByRole("textbox", { name: m.policySource() });
}

describe("/policies/new", () => {
  beforeEach(() => {
    toastQueue.clear();
  });

  it("shows the breadcrumbs, the fields and the actions", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies/new");

    const name = await findName();
    expect(name).toHaveAttribute("placeholder", m.policyName());
    expect(name).toHaveValue("");
    expect(codeEditorText(await findSource())).toBe("");
    expect(screen.getByRole("heading", { level: 1, name: m.policyNew() })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.policies() })).toHaveAttribute(
      "href",
      "/policies",
    );
    expect(within(breadcrumbs).getByText(m.policyNew())).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("button", { name: m.policyCreate() })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.cancel() })).toBeInTheDocument();
  });

  it("is a page that doesn't exist without the create of every field", async () => {
    server.use(...signedIn(), ...lists());
    // After signedIn(), whose permissions it replaces: the name, but not the source.
    server.use(permissions(["policy:read", "policy:create:name"]));
    renderRoute("/policies/new");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: m.policyName() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.policyCreate() })).not.toBeInTheDocument();
    // In the app's frame, with its navigation.
    expect(screen.getByRole("navigation", { name: m.mainNavigation() })).toBeInTheDocument();
  });

  it("creates the policy and replaces the page with its own", async () => {
    const bodies: Array<CreatePolicyRequest> = [];
    server.use(...signedIn(), ...lists(), createPolicy(bodies));
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    await user.type(await findName(), "writers");
    // user.type reads braces and brackets as keys: paste the Cedar as it is.
    await user.click(await findSource());
    await user.paste(source);
    const create = screen.getByRole("button", { name: m.policyCreate() });
    await user.click(create);

    expect(create).toHaveAttribute("data-pending");
    expect(await screen.findByRole("heading", { level: 1, name: "writers" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/policies/${created}`);
    expect(screen.getByText(m.policyCreated({ name: "writers" }))).toBeInTheDocument();
    const saved = await findSource();
    expect(saved).toHaveAttribute("aria-readonly", "true");
    expect(codeEditorText(saved)).toBe(source);
    expect(bodies).toEqual([{ name: "writers", source }]);

    // The create page is gone from the history: Back leads to the page before it.
    router.history.back();
    await waitFor(() => {
      expect(router.state.location.pathname).not.toBe("/policies/new");
    });
  });

  it("creates a policy from a template", async () => {
    const bodies: Array<CreatePolicyRequest> = [];
    server.use(...signedIn(), ...lists(), ...templateLists(), createPolicy(bodies));
    const user = userEvent.setup();
    renderRoute("/policies/new");
    const sourceField = await findSource();

    await insertTemplate(user);

    await waitFor(() => {
      expect(sourceField).toHaveFocus();
    });
    expect(codeEditorText(sourceField)).toBe(template.source);
    expect(await findName()).toHaveValue(template.name);
    await user.click(screen.getByRole("button", { name: m.policyCreate() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: template.name }),
    ).toBeInTheDocument();
    expect(bodies).toEqual([template]);
  });

  it("adds a template below the source and keeps the name, and undo takes it back", async () => {
    server.use(...signedIn(), ...lists(), ...templateLists());
    const user = userEvent.setup();
    renderRoute("/policies/new");
    await user.type(await findName(), "mine");
    const sourceField = await findSource();
    await user.click(sourceField);
    await user.paste(source);

    await insertTemplate(user);

    await waitFor(() => {
      expect(sourceField).toHaveFocus();
    });
    expect(codeEditorText(sourceField)).toBe(`${source}\n\n${template.source}`);
    expect(await findName()).toHaveValue("mine");

    await user.keyboard("{Control>}z{/Control}");
    expect(codeEditorText(sourceField)).toBe(source);
  });

  it("changes nothing on Cancel in the template dialog", async () => {
    server.use(...signedIn(), ...lists(), ...templateLists());
    const user = userEvent.setup();
    renderRoute("/policies/new");
    const sourceField = await findSource();

    const open = screen.getByRole("button", { name: m.policyTemplateUse() });
    await user.click(open);
    const dialog = await screen.findByRole("dialog", { name: m.policyTemplateUse() });
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));

    await waitFor(() => {
      expect(open).toHaveFocus();
    });
    expect(codeEditorText(sourceField)).toBe("");
    expect(await findName()).toHaveValue("");
  });

  it("goes to the policy's page with only its id", async () => {
    const bodies: Array<CreatePolicyRequest> = [];
    server.use(...signedIn(), ...lists(), createPolicy(bodies, { idOnly: true }));
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    await user.type(await findName(), "writers");
    await user.click(await findSource());
    await user.paste(source);
    await user.click(screen.getByRole("button", { name: m.policyCreate() }));

    expect(await screen.findByRole("heading", { level: 1, name: created })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/policies/${created}`);
    expect(screen.getByText(m.policyCreated({ name: created }))).toBeInTheDocument();
  });

  it("shows the errors of an invalid name and source and creates nothing", async () => {
    const bodies: Array<CreatePolicyRequest> = [];
    server.use(...signedIn(), ...lists(), createPolicy(bodies));
    const user = userEvent.setup();
    renderRoute("/policies/new");

    const name = await findName();
    await user.type(name, " ");
    // A field shows its error once the user has left it.
    await user.click(await findSource());
    await user.click(screen.getByRole("button", { name: m.policyCreate() }));

    const alerts = screen.getAllByRole("alert");
    expect(alerts.map((alert) => alert.textContent)).toEqual([
      policyNameSchema.safeParse(" ").error?.issues[0]?.message,
      policySourceSchema.safeParse("").error?.issues[0]?.message,
    ]);
    expect(name).toBeInvalid();
    expect(await findSource()).toBeInvalid();
    expect(screen.getByRole("button", { name: m.policyCreate() })).toBeDisabled();
    expect(bodies).toEqual([]);
  });

  it("shows a taken name on its field, until the user changes it", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(409, "https://pkgsilo/problems/policy-name-taken", "Policy name taken"),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    const name = await findName();
    await user.click(await findSource());
    await user.paste(source);
    await user.type(name, "readers{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.policyNameTaken());
    expect(name).toBeInvalid();
    expect(name).toHaveValue("readers");
    expect(router.state.location.pathname).toBe("/policies/new");

    await user.type(name, "2");

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.policyCreate() })).toBeEnabled();
  });

  it("shows the API's reason for an invalid source on its field", async () => {
    const reason = 'unknown action "fly"';
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(
        422,
        "https://pkgsilo/problems/invalid-policy",
        "Invalid policy",
        `The policy is invalid: ${reason}`,
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    await user.type(await findName(), "writers");
    const sourceField = await findSource();
    await user.click(sourceField);
    await user.paste(source);
    await user.click(screen.getByRole("button", { name: m.policyCreate() }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      m.policySourceInvalidReason({ reason }),
    );
    expect(sourceField).toBeInvalid();
    expect(codeEditorText(sourceField)).toBe(source);
    expect(router.state.location.pathname).toBe("/policies/new");

    await user.click(sourceField);
    await user.keyboard(" ");

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps the input after a failure, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(403, "https://pkgsilo/problems/forbidden", "Forbidden"),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    await user.type(await findName(), "writers");
    await user.click(await findSource());
    await user.paste(source);
    await user.click(screen.getByRole("button", { name: m.policyCreate() }));

    expect(await screen.findByText(m.policyCreateForbidden())).toBeInTheDocument();
    expect(await findName()).toHaveValue("writers");
    expect(codeEditorText(await findSource())).toBe(source);
    expect(router.state.location.pathname).toBe("/policies/new");
  });

  it("leads back to the list on Cancel", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const { router } = renderRoute("/policies/new");

    await findName();
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.policies() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/policies");
  });

  it("is reached from the list's header and its empty state", async () => {
    server.use(...signedIn(), ...lists([]));
    const user = userEvent.setup();
    const { router } = renderRoute("/policies");

    expect(await screen.findByText(m.policiesEmpty())).toBeInTheDocument();
    // The header's button, then the empty state's.
    const newPolicy = (index: number) =>
      screen.getAllByRole("button", { name: m.policyNew() })[index] ?? document.body;
    expect(screen.getAllByRole("button", { name: m.policyNew() })).toHaveLength(2);

    await user.click(newPolicy(1));
    expect(await findName()).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/policies/new");

    await user.click(screen.getByRole("button", { name: m.cancel() }));
    await screen.findByText(m.policiesEmpty());
    await user.click(newPolicy(0));
    expect(await findName()).toBeInTheDocument();
  });
});
