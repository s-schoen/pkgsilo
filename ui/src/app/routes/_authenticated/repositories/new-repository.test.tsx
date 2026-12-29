import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { repositoryDescriptionSchema } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { CreateRepositoryRequest } from "@/api/gen/client/model/createRepositoryRequest.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const created = "00000000-0000-4000-8000-000000000442";

const description = "Team packages\n\n* nightly";

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description: "",
  createdBy: testIdentity.id,
};

// releases, which the actor may link; legacy, which has expired; and audit, which the actor may
// only read.
const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  expiresAt: null,
  allowedActions: ["signingkey:use"],
};
const legacy: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000602",
  name: "legacy",
  fingerprint: "FEDCBA9876543210FEDCBA9876543210FEDCBA98",
  expiresAt: "2026-06-30T00:00:00Z",
  allowedActions: ["signingkey:use"],
};
const audit: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000603",
  name: "audit",
  expiresAt: null,
  allowedActions: [],
};

// The API's lists: the repositories, before the create, and after it the created one too; the
// identities that resolve who created a repository; and the signing keys that it may link.
function lists(repositories: Array<RepositoryResponse> = [internal]) {
  return [
    getListSigningKeysMockHandler({
      data: [releases, legacy, audit],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListRepositoriesMockHandler({
      data: repositories,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers a create with the created repository, or with its id alone, as the API answers an actor
// who may create but not read it, and records the bodies of the requests.
function createRepository(bodies: Array<CreateRepositoryRequest>, { idOnly = false } = {}) {
  return http.post("/api/v1/repositories", async ({ request }) => {
    const body = (await request.json()) as CreateRepositoryRequest;
    bodies.push(body);
    // A moment, as the API takes one, so that the pending button shows.
    await delay(20);
    const repository = idOnly
      ? { id: created }
      : { id: created, description: "", ...body, createdBy: testIdentity.id };
    server.use(...lists([internal, repository]));
    return HttpResponse.json({ data: repository }, { status: 201 });
  });
}

// Answers a create with a problem of this status and type.
function createProblem(status: number, type: string, title: string) {
  return http.post("/api/v1/repositories", () =>
    HttpResponse.json(
      { type, title, status },
      { status, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

async function findName() {
  return screen.findByRole("textbox", { name: m.repositoryName() });
}

function queryDescription() {
  return screen.queryByRole("textbox", { name: m.repositoryDescription() });
}

async function findDescription() {
  return screen.findByRole("textbox", { name: m.repositoryDescription() });
}

// Picks the format with this label in the format's select.
async function pickFormat(user: ReturnType<typeof userEvent.setup>, label: string) {
  await user.click(screen.getByRole("button", { name: new RegExp(m.repositoryFormat()) }));
  await user.click(await screen.findByRole("option", { name: new RegExp(`^${label}`) }));
}

function querySigningKey() {
  return screen.queryByRole("button", { name: new RegExp(m.repositorySigningKey()) });
}

// Opens the signing key's select and returns the labels of its options.
async function openSigningKeys(user: ReturnType<typeof userEvent.setup>) {
  const select = querySigningKey();
  if (select === null) {
    throw new Error("no signing key's select");
  }
  await user.click(select);
  await screen.findByRole("listbox");
  return screen.getAllByRole("option");
}

describe("/repositories/new", () => {
  beforeEach(() => {
    toastQueue.clear();
  });

  it("shows the breadcrumbs, the fields and the actions", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories/new");

    const name = await findName();
    expect(name).toHaveAttribute("placeholder", m.repositoryName());
    expect(name).toHaveValue("");
    const descriptionField = await findDescription();
    expect(codeEditorText(descriptionField)).toBe("");
    expect(descriptionField).toHaveAccessibleDescription(m.markdownEditorHint());
    expect(screen.getByText(m.repositoryFixedHint())).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: m.repositoryNew() })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.repositories() })).toHaveAttribute(
      "href",
      "/repositories",
    );
    expect(screen.getByRole("button", { name: m.repositoryCreate() })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.cancel() })).toBeInTheDocument();
  });

  it("is a page that doesn't exist without the creates of the name and the format", async () => {
    server.use(...signedIn(), ...lists());
    // After signedIn(), whose permissions it replaces: the name, but not the format.
    server.use(permissions(["repository:read", "repository:create:name"]));
    renderRoute("/repositories/new");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: m.repositoryName() })).not.toBeInTheDocument();
    // In the app's frame, with its navigation.
    expect(screen.getByRole("navigation", { name: m.mainNavigation() })).toBeInTheDocument();
  });

  it("leaves the description out without its create", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies));
    server.use(
      permissions(["repository:read", "repository:create:name", "repository:create:format"]),
    );
    const user = userEvent.setup();
    renderRoute("/repositories/new");

    await user.type(await findName(), "public");
    expect(queryDescription()).not.toBeInTheDocument();
    expect(querySigningKey()).not.toBeInTheDocument();
    await pickFormat(user, m.repositoryFormatRpm());
    await user.click(screen.getByRole("button", { name: m.repositoryCreate() }));

    expect(await screen.findByRole("heading", { level: 1, name: "public" })).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "public", format: "rpm" }]);
  });

  it("creates the repository and replaces the page with its own", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies));
    const user = userEvent.setup();
    const { router } = renderRoute("/repositories/new");

    await user.type(await findName(), "public");
    await pickFormat(user, m.repositoryFormatDeb());
    await user.click(await findDescription());
    await user.paste(description);
    const create = screen.getByRole("button", { name: m.repositoryCreate() });
    await user.click(create);

    expect(create).toHaveAttribute("data-pending");
    expect(await screen.findByRole("heading", { level: 1, name: "public" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/repositories/${created}`);
    expect(screen.getByText(m.repositoryCreated({ name: "public" }))).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "public", format: "deb", description }]);

    // The create page is gone from the history: Back leads to the page before it.
    router.history.back();
    await waitFor(() => {
      expect(router.state.location.pathname).not.toBe("/repositories/new");
    });
  });

  it("offers the keys that the actor may link, and signs the repository with the picked one", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies));
    const user = userEvent.setup();
    renderRoute("/repositories/new");

    await user.type(await findName(), "public");
    await pickFormat(user, m.repositoryFormatDeb());
    expect(querySigningKey()).toHaveTextContent(m.repositoryUnsigned());
    // Unsigned, and releases: legacy has expired, and the actor may not use audit.
    const options = await openSigningKeys(user);
    expect(options.map((option) => option.textContent)).toEqual([
      `${m.repositoryUnsigned()}${m.repositoryUnsignedHint()}`,
      "releases…89ABCDEF01234567",
    ]);
    await user.click(options[1]);
    await user.click(screen.getByRole("button", { name: m.repositoryCreate() }));

    expect(await screen.findByRole("heading", { level: 1, name: "public" })).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "public", format: "deb", signingKeyId: releases.id }]);
    expect(await screen.findByRole("link", { name: "releases" })).toHaveAttribute(
      "href",
      `/signing-keys/${releases.id}`,
    );
  });

  it.each([
    [404, "https://pkgsilo/problems/signing-key-not-found", m.repositorySigningKeyNotFound()],
    [422, "https://pkgsilo/problems/signing-key-expired", m.repositorySigningKeyExpired()],
  ])(
    "shows a signing key that the API rejects with %i on its select",
    async (status, type, message) => {
      server.use(...signedIn(), ...lists(), createProblem(status, type, "Rejected"));
      const user = userEvent.setup();
      const { router } = renderRoute("/repositories/new");

      await user.type(await findName(), "public");
      await pickFormat(user, m.repositoryFormatDeb());
      const options = await openSigningKeys(user);
      await user.click(options[1]);
      await user.click(screen.getByRole("button", { name: m.repositoryCreate() }));

      expect(await screen.findByRole("alert")).toHaveTextContent(message);
      expect(router.state.location.pathname).toBe("/repositories/new");
    },
  );

  it("goes to the repository's page with only its id", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies, { idOnly: true }));
    const user = userEvent.setup();
    const { router } = renderRoute("/repositories/new");

    await user.type(await findName(), "public");
    await pickFormat(user, m.repositoryFormatRpm());
    await user.click(screen.getByRole("button", { name: m.repositoryCreate() }));

    expect(await screen.findByRole("heading", { level: 1, name: created })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/repositories/${created}`);
    expect(bodies).toEqual([{ name: "public", format: "rpm" }]);
  });

  it("shows the errors of an invalid name and a missing format and creates nothing", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies));
    const user = userEvent.setup();
    renderRoute("/repositories/new");

    const name = await findName();
    await user.type(name, "Public");
    // A field shows its error once the user has left it: the name, then the format's select.
    await user.tab();
    await user.tab();

    const alerts = await screen.findAllByRole("alert");
    expect(alerts.map((alert) => alert.textContent)).toEqual([
      m.repositoryNameInvalid(),
      m.repositoryFormatRequired(),
    ]);
    expect(name).toBeInvalid();
    expect(screen.getByRole("button", { name: m.repositoryCreate() })).toBeDisabled();
    expect(bodies).toEqual([]);
  });

  it("starts a new line on Enter in the description, which submits nothing", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), createRepository(bodies));
    const user = userEvent.setup();
    renderRoute("/repositories/new");

    // Without the description, the form is ready to submit.
    await user.type(await findName(), "public");
    await pickFormat(user, m.repositoryFormatDeb());
    const descriptionField = await findDescription();
    await user.click(descriptionField);
    await user.paste("Team packages");
    await user.keyboard("{Enter}");
    await user.paste("nightly");

    expect(codeEditorText(descriptionField)).toBe("Team packages\nnightly");
    const create = screen.getByRole("button", { name: m.repositoryCreate() });
    expect(create).not.toHaveAttribute("data-pending");
    await user.click(create);

    // Only the button's request, with both lines.
    expect(await screen.findByRole("heading", { level: 1, name: "public" })).toBeInTheDocument();
    expect(bodies).toEqual([
      { name: "public", format: "deb", description: "Team packages\nnightly" },
    ]);
  });

  it("shows the error of an invalid description on its editor", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute("/repositories/new");

    const invalid = "Team\u0007packages";
    const descriptionField = await findDescription();
    await user.click(descriptionField);
    await user.paste(invalid);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.tab();

    const message = repositoryDescriptionSchema.safeParse(invalid).error?.issues[0]?.message ?? "";
    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    expect(descriptionField).toBeInvalid();
    expect(descriptionField).toHaveAccessibleDescription(`${m.markdownEditorHint()} ${message}`);
    expect(screen.getByRole("button", { name: m.repositoryCreate() })).toBeDisabled();
  });

  it("shows a taken name on its field, until the user changes it", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      createProblem(409, "https://pkgsilo/problems/repository-name-taken", "Repository name taken"),
    );
    const user = userEvent.setup();
    const { router } = renderRoute("/repositories/new");

    const name = await findName();
    await pickFormat(user, m.repositoryFormatDeb());
    await user.type(name, "internal{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.repositoryNameTaken());
    expect(name).toBeInvalid();
    expect(name).toHaveValue("internal");
    expect(router.state.location.pathname).toBe("/repositories/new");

    await user.type(name, "2");

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.repositoryCreate() })).toBeEnabled();
  });

  it("keeps the input after a failure, which a toast shows", async () => {
    server.use(...signedIn(), ...lists(), createProblem(403, "about:blank", "Forbidden"));
    const user = userEvent.setup();
    const { router } = renderRoute("/repositories/new");

    await user.type(await findName(), "public");
    await pickFormat(user, m.repositoryFormatDeb());
    await user.click(screen.getByRole("button", { name: m.repositoryCreate() }));

    expect(await screen.findByText(m.repositoryCreateForbidden())).toBeInTheDocument();
    expect(await findName()).toHaveValue("public");
    expect(router.state.location.pathname).toBe("/repositories/new");
  });

  it("leads back to the list on Cancel", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const { router } = renderRoute("/repositories/new");

    await findName();
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.repositories() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/repositories");
  });
});
