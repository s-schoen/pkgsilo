import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PatchRepositoryRequest } from "@/api/gen/client/model/patchRepositoryRequest.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const hour = 60 * 60 * 1000;

// A description in Markdown, which the page renders.
const description = "# Internal\n\nPackages of the team:\n\n- nightly\n- stable";

// Every action on a repository: the actor may do everything to internal.
const allowedActions = Object.values(RepositoryResponseAllowedActionsItem);

// releases, which signs internal; nightly, which the actor may link too; legacy, which has
// expired; and audit, which the actor may only read.
const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  expiresAt: null,
  allowedActions: ["signingkey:use"],
};
const nightly: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000604",
  name: "nightly",
  fingerprint: "00112233445566778899AABBCCDDEEFF00112233",
  expiresAt: "2099-12-31T00:00:00Z",
  allowedActions: ["signingkey:use"],
};
const legacy: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000602",
  name: "legacy",
  expiresAt: "2026-06-30T00:00:00Z",
  allowedActions: ["signingkey:use"],
};
const audit: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000603",
  name: "audit",
  expiresAt: null,
  allowedActions: [],
};

// A key that the actor can't read.
const hiddenKeyId = "00000000-0000-4000-8000-000000000699";

// internal, a deb repository that the signed-in identity created and changed; el9, an rpm
// repository without a description that the actor may only read; and a repository of which the
// actor reads only the id and a creator that it can't read.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description,
  signingKeyId: releases.id,
  createdBy: testIdentity.id,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: testIdentity.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
  allowedActions,
};
const el9: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000402",
  name: "el9",
  format: "rpm",
  description: "",
  signingKeyId: null,
  createdBy: testIdentity.id,
  allowedActions: [],
};
const hidden: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000403",
  createdBy: "00000000-0000-4000-8000-000000000099",
};

// The repositories that the API has: all three at the start of each test, without the ones that a
// delete removed, so that the list's refetch after it lists what's left.
let stored: Array<RepositoryResponse> = [];

// The API's lists: the repositories, the identities that resolve who created and changed them,
// the signing keys that sign them, and the repositories' distributions and packages, of which there
// are none.
function lists() {
  return [
    getListSigningKeysMockHandler({
      data: [releases, legacy, audit, nightly],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/repositories/:id/distributions", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    http.get("/api/v1/repositories/:id/packages", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    getListRepositoriesMockHandler(() => ({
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

// Answers a patch with the patched repository, which the API keeps, and records the bodies of the
// requests.
function patchRepository(bodies: Array<PatchRepositoryRequest>) {
  return http.patch("/api/v1/repositories/:id", async ({ params, request }) => {
    const body = (await request.json()) as PatchRepositoryRequest;
    bodies.push(body);
    stored = stored.map((repository) =>
      repository.id === params.id ? { ...repository, ...body } : repository,
    );
    return HttpResponse.json({ data: stored.find(({ id }) => id === params.id) });
  });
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

function descriptionSection() {
  return screen.getByRole("region", { name: m.description() });
}

// Presses Edit in the description's section and returns the editor, once it has the focus.
async function editDescription(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: m.descriptionEdit() }));
  const editor = await screen.findByRole("textbox", { name: m.description() });
  await waitFor(() => {
    expect(editor).toHaveFocus();
  });
  return editor;
}

// Replaces the text of the editor, which has the focus.
async function replaceDescription(user: ReturnType<typeof userEvent.setup>, text: string) {
  await user.keyboard("{Control>}a{/Control}{Backspace}");
  if (text !== "") {
    await user.paste(text);
  }
}

// Opens the page's ⋯ menu, picks Change signing key, and returns its dialog.
async function openChangeSigningKey(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: m.repositoryActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.repositoryChangeSigningKey() }));
  return screen.findByRole("dialog", { name: m.repositoryChangeSigningKey() });
}

// Picks the option with this label in the dialog's select, then saves.
async function pickSigningKey(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  label: string,
) {
  await user.click(
    within(dialog).getByRole("button", { name: new RegExp(m.repositorySigningKey()) }),
  );
  await user.click(await screen.findByRole("option", { name: new RegExp(`^${label}`) }));
  await user.click(
    within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
  );
}

// Opens the page's ⋯ menu, picks Delete, and returns the dialog that asks first.
async function openDelete(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(screen.getByRole("button", { name: m.repositoryActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.repositoryDelete() }));
  return screen.findByRole("alertdialog", { name: m.repositoryDeleteTitle({ name }) });
}

describe("/repositories/$id", () => {
  // Edit loads the editor on demand, which would count towards the first test's timeout.
  beforeAll(async () => {
    await import("@/components/markdown/markdown-editor.tsx");
  });

  beforeEach(() => {
    toastQueue.clear();
    stored = [internal, el9, hidden];
  });

  it("shows the repository's name as the title, its description and its properties", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${internal.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "internal" })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.repositories() })).toHaveAttribute(
      "href",
      "/repositories",
    );
    expect(within(breadcrumbs).getByText("internal")).toHaveAttribute("aria-current", "page");

    expect(property(m.repositoryFormat())).toHaveTextContent(m.repositoryFormatDeb());
    expect(
      within(property(m.repositorySigningKey())).getByRole("link", { name: "releases" }),
    ).toHaveAttribute("href", `/signing-keys/${releases.id}`);
    expect(property(m.repositorySigningKey())).toHaveTextContent("…89ABCDEF01234567");
    expect(
      within(property(m.repositoryCreatedBy())).getByRole("link", {
        name: testIdentity.displayName,
      }),
    ).toHaveAttribute("href", `/identities/${testIdentity.id}`);
    expect(within(property(m.repositoryCreatedAt())).getByRole("img")).toHaveTextContent(
      "2 days ago",
    );
    expect(within(property(m.repositoryUpdatedAt())).getByRole("img")).toHaveTextContent(
      "3 hours ago",
    );

    // The description, rendered as Markdown below the section's heading.
    const section = descriptionSection();
    expect(within(section).getByRole("heading", { level: 2 })).toHaveTextContent(m.description());
    expect(within(section).getByRole("heading", { level: 3 })).toHaveTextContent("Internal");
    expect(
      within(section)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["nightly", "stable"]);
    // The name and the format are fixed: there's nothing to edit them with.
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("says that a repository has no description", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${el9.id}`);

    await screen.findByRole("heading", { level: 1, name: "el9" });
    expect(descriptionSection()).toHaveTextContent(m.descriptionEmpty());
    expect(property(m.repositoryFormat())).toHaveTextContent(m.repositoryFormatRpm());
    expect(property(m.repositorySigningKey())).toHaveTextContent(m.repositoryUnsigned());
  });

  it("shows a signing key that the actor can't read as hidden, not as unsigned", async () => {
    stored = [{ ...el9, signingKeyId: hiddenKeyId }];
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${el9.id}`);

    await screen.findByRole("heading", { level: 1, name: "el9" });
    expect(property(m.repositorySigningKey())).toHaveTextContent(m.signingKeyHidden());
    expect(within(property(m.repositorySigningKey())).queryByRole("link")).not.toBeInTheDocument();
  });

  it("falls back to the id and hides the fields it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${hidden.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: hidden.id })).toBeInTheDocument();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual([
      m.repositoryCreatedBy(),
    ]);
    expect(property(m.repositoryCreatedBy())).toHaveTextContent(m.identityUnknown());
    expect(screen.queryByRole("button", { name: m.repositoryActions() })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: m.description() })).not.toBeInTheDocument();
  });

  it("shows the page that doesn't exist for an unknown id", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/repositories/00000000-0000-4000-8000-000000000042");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("links the breadcrumb to the list only where the actor may open it", async () => {
    server.use(...signedIn(), ...lists());
    server.use(permissions([]));
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(
      within(breadcrumbs).queryByRole("link", { name: m.repositories() }),
    ).not.toBeInTheDocument();
    expect(within(breadcrumbs).getByText(m.repositories())).toBeInTheDocument();
  });

  it("edits the description in the Markdown editor and saves only it", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const editor = await editDescription(user);
    expect(codeEditorText(editor)).toBe(description);
    await replaceDescription(user, "Line **one**\n\nLine two");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    await waitFor(() => {
      expect(within(descriptionSection()).getByText("one").tagName).toBe("STRONG");
    });
    expect(screen.queryByRole("textbox", { name: m.description() })).not.toBeInTheDocument();
    expect(bodies).toEqual([{ description: "Line **one**\n\nLine two" }]);
  });

  it("shows a description that is nested too deeply as it is, until an edit fixes it", async () => {
    const tooDeep = `${">".repeat(3000)} Internal`;
    stored = [{ ...internal, description: tooDeep }];
    // React reports what the page catches.
    vi.spyOn(console, "error").mockImplementation(() => {});
    server.use(...signedIn(), ...lists(), patchRepository([]));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    expect(within(descriptionSection()).getByText(tooDeep)).toBeInTheDocument();

    await editDescription(user);
    await replaceDescription(user, "> Internal");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    await waitFor(() => {
      expect(descriptionSection().querySelector("blockquote")).toHaveTextContent("Internal");
    });
    expect(within(descriptionSection()).queryByText(tooDeep)).not.toBeInTheDocument();
  });

  it("removes the description when the user empties it", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await editDescription(user);
    await replaceDescription(user, "");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    expect(await screen.findByText(m.descriptionEmpty())).toBeInTheDocument();
    expect(bodies).toEqual([{ description: "" }]);
  });

  it("shows a description that the API rejects under the editor, which keeps the draft", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/repositories/:id", () =>
        problem(422, "https://pkgsilo/problems/invalid-body", "Invalid request body"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const editor = await editDescription(user);
    await user.keyboard("{Control>}{End}{/Control}");
    await user.paste(" and more");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    expect(await screen.findByRole("alert")).toHaveTextContent(m.repositoryDescriptionInvalid());
    expect(editor).toBeInvalid();
    expect(codeEditorText(editor)).toBe(`${description} and more`);
  });

  it("keeps the draft when the save is denied, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/repositories/:id", () =>
        problem(403, "https://pkgsilo/problems/fields-denied", "Fields denied"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const editor = await editDescription(user);
    await user.keyboard("{Control>}{End}{/Control}");
    await user.paste("!");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    expect(await screen.findByText(m.repositorySaveForbidden())).toBeInTheDocument();
    expect(codeEditorText(editor)).toBe(`${description}!`);
  });

  it("discards the draft on Cancel without saving", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await editDescription(user);
    await replaceDescription(user, "");
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(screen.queryByRole("textbox", { name: m.description() })).not.toBeInTheDocument();
    expect(within(descriptionSection()).getByRole("heading", { level: 3 })).toHaveTextContent(
      "Internal",
    );
    expect(bodies).toEqual([]);
  });

  it("offers no Edit and no menu where the actor may only read the repository", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${el9.id}`);

    await screen.findByRole("heading", { level: 1, name: "el9" });
    expect(descriptionSection()).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.descriptionEdit() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.repositoryActions() })).not.toBeInTheDocument();
  });

  it("deletes the repository from its menu, after saying that everything in it goes too", async () => {
    const requested: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/repositories/:id", ({ params }) => {
        requested.push(String(params.id));
        stored = stored.filter(({ id }) => id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const dialog = await openDelete(user, "internal");
    expect(within(dialog).getByText(m.repositoryDeleteDescription())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.repositoryDelete() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.repositories() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/repositories");
    expect(screen.getByText(m.repositoryDeleted({ name: "internal" }))).toBeInTheDocument();
    expect(requested).toEqual([internal.id]);
  });

  it("keeps the page and its dialog when the delete fails, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/repositories/:id", () => problem(403, "about:blank", "Forbidden")),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const dialog = await openDelete(user, "internal");
    await user.click(within(dialog).getByRole("button", { name: m.repositoryDelete() }));

    expect(
      await screen.findByText(m.repositoriesDeleteForbidden({ count: 1 })),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/repositories/${internal.id}`);
    // The dialog stays, so that the user can try again; Cancel goes back to the page.
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(() => {
      // The toast is an alertdialog too.
      expect(
        screen.queryByRole("alertdialog", {
          name: m.repositoryDeleteTitle({ name: "internal" }),
        }),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByRole("heading", { level: 1, name: "internal" })).toBeInTheDocument();
  });

  it("offers the keys that the actor may link, and links the picked one", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const dialog = await openChangeSigningKey(user);
    expect(within(dialog).getByText(m.repositorySigningKeyNote())).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: new RegExp(m.repositorySigningKey()) }),
    );
    // Unsigned, then the keys that the actor may use and that haven't expired.
    const options = await screen.findAllByRole("option");
    expect(options.map((option) => option.textContent)).toEqual([
      `${m.repositoryUnsigned()}${m.repositoryUnsignedHint()}`,
      "releases…89ABCDEF01234567",
      "nightly…CCDDEEFF00112233",
    ]);
    await user.click(options[2]);
    await user.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    expect(
      await screen.findByText(m.repositorySigningKeyChanged({ name: "internal" })),
    ).toBeInTheDocument();
    expect(bodies).toEqual([{ signingKeyId: nightly.id }]);
    await waitFor(() => {
      expect(
        within(property(m.repositorySigningKey())).getByRole("link", { name: "nightly" }),
      ).toBeInTheDocument();
    });
  });

  it("unlinks the signing key with Unsigned", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await pickSigningKey(user, await openChangeSigningKey(user), m.repositoryUnsigned());

    expect(
      await screen.findByText(m.repositorySigningKeyUnlinked({ name: "internal" })),
    ).toBeInTheDocument();
    expect(bodies).toEqual([{ signingKeyId: null }]);
    expect(property(m.repositorySigningKey())).toHaveTextContent(m.repositoryUnsigned());
  });

  it("keeps a linked key that the actor can't read as the select's value", async () => {
    stored = [{ ...internal, signingKeyId: hiddenKeyId }];
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    const dialog = await openChangeSigningKey(user);

    expect(
      within(dialog).getByRole("button", { name: new RegExp(m.repositorySigningKey()) }),
    ).toHaveTextContent(m.signingKeyHidden());
  });

  it.each([
    [404, "https://pkgsilo/problems/signing-key-not-found", m.repositorySigningKeyNotFound()],
    [422, "https://pkgsilo/problems/signing-key-expired", m.repositorySigningKeyExpired()],
  ])(
    "shows a key that the API rejects with %i on the select, and keeps the dialog",
    async (status, type, message) => {
      server.use(
        ...signedIn(),
        ...lists(),
        http.patch("/api/v1/repositories/:id", () => problem(status, type, "Rejected")),
      );
      const user = userEvent.setup();
      renderRoute(`/repositories/${internal.id}`);

      await screen.findByRole("heading", { level: 1, name: "internal" });
      const dialog = await openChangeSigningKey(user);
      await pickSigningKey(user, dialog, "nightly");

      expect(await within(dialog).findByText(message)).toBeInTheDocument();
      expect(
        screen.getByRole("dialog", { name: m.repositoryChangeSigningKey() }),
      ).toBeInTheDocument();
      // The change rolled back.
      await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
      await waitFor(() => {
        expect(
          screen.queryByRole("dialog", { name: m.repositoryChangeSigningKey() }),
        ).not.toBeInTheDocument();
      });
      expect(
        within(property(m.repositorySigningKey())).getByRole("link", { name: "releases" }),
      ).toBeInTheDocument();
    },
  );

  it("shows a denied link in a toast", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/repositories/:id", () => problem(403, "about:blank", "Forbidden")),
    );
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await pickSigningKey(user, await openChangeSigningKey(user), "nightly");

    expect(await screen.findByText(m.repositorySigningKeyForbidden())).toBeInTheDocument();
  });

  it("offers only the change of the signing key with only its update", async () => {
    stored = [{ ...internal, allowedActions: ["repository:update:signingKeyId"] }];
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await user.click(screen.getByRole("button", { name: m.repositoryActions() }));

    expect((await screen.findAllByRole("menuitem")).map((item) => item.textContent)).toEqual([
      m.repositoryChangeSigningKey(),
    ]);
  });
});
