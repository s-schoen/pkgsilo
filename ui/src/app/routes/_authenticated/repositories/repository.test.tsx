import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { getListRepositoriesMockHandler } from "@/api/gen/client/repositories/repositories.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PatchRepositoryRequest } from "@/api/gen/client/model/patchRepositoryRequest.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const hour = 60 * 60 * 1000;

// A description in Markdown, which the page shows as raw text, with its line breaks and indentation.
const description = "# Internal\n\nPackages of the team:\n\n  * nightly\n  * stable";

// Every action on a repository: the actor may do everything to internal.
const allowedActions = Object.values(RepositoryResponseAllowedActionsItem);

// internal, a deb repository that the signed-in identity created and changed; el9, an rpm
// repository without a description that the actor may only read; and a repository of which the
// actor reads only the id and a creator that it can't read.
const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
  description,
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
// and the repositories' distributions and packages, of which there are none.
function lists() {
  return [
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
  return screen.getByRole("region", { name: m.repositoryDescription() });
}

// Opens the page's ⋯ menu, picks Delete, and returns the dialog that asks first.
async function openDelete(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(screen.getByRole("button", { name: m.repositoryActions() }));
  await user.click(await screen.findByRole("menuitem", { name: m.repositoryDelete() }));
  return screen.findByRole("alertdialog", { name: m.repositoryDeleteTitle({ name }) });
}

describe("/repositories/$id", () => {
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

    // The description as written, line breaks and indentation included, not rendered as Markdown.
    const section = descriptionSection();
    expect(within(section).getByRole("heading", { level: 2 })).toHaveTextContent(
      m.repositoryDescription(),
    );
    expect(section.querySelector("p")?.textContent).toBe(description);
    expect(within(section).queryByRole("heading", { level: 1 })).not.toBeInTheDocument();
    // The name and the format are fixed: there's nothing to edit them with.
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("says that a repository has no description", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${el9.id}`);

    await screen.findByRole("heading", { level: 1, name: "el9" });
    expect(descriptionSection()).toHaveTextContent(m.repositoryDescriptionEmpty());
    expect(property(m.repositoryFormat())).toHaveTextContent(m.repositoryFormatRpm());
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
    expect(
      screen.queryByRole("region", { name: m.repositoryDescription() }),
    ).not.toBeInTheDocument();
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

  it("edits the description in a plain text area and saves only it", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionEdit() }));
    const editor = screen.getByRole("textbox", { name: m.repositoryDescription() });
    expect(editor).toHaveValue(description);
    await user.clear(editor);
    await user.type(editor, "Line one{Enter}{Enter}Line two");
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionSave() }));

    await waitFor(() => {
      expect(descriptionSection().querySelector("p")?.textContent).toBe("Line one\n\nLine two");
    });
    expect(
      screen.queryByRole("textbox", { name: m.repositoryDescription() }),
    ).not.toBeInTheDocument();
    expect(bodies).toEqual([{ description: "Line one\n\nLine two" }]);
  });

  it("removes the description when the user empties it", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionEdit() }));
    await user.clear(screen.getByRole("textbox", { name: m.repositoryDescription() }));
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionSave() }));

    expect(await screen.findByText(m.repositoryDescriptionEmpty())).toBeInTheDocument();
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
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionEdit() }));
    const editor = screen.getByRole("textbox", { name: m.repositoryDescription() });
    await user.type(editor, " and more");
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionSave() }));

    expect(await screen.findByRole("alert")).toHaveTextContent(m.repositoryDescriptionInvalid());
    expect(editor).toBeInvalid();
    expect(editor).toHaveValue(`${description} and more`);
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
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionEdit() }));
    const editor = screen.getByRole("textbox", { name: m.repositoryDescription() });
    await user.type(editor, "!");
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionSave() }));

    expect(await screen.findByText(m.repositorySaveForbidden())).toBeInTheDocument();
    expect(editor).toHaveValue(`${description}!`);
  });

  it("discards the draft on Cancel without saving", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(...signedIn(), ...lists(), patchRepository(bodies));
    const user = userEvent.setup();
    renderRoute(`/repositories/${internal.id}`);

    await screen.findByRole("heading", { level: 1, name: "internal" });
    await user.click(screen.getByRole("button", { name: m.repositoryDescriptionEdit() }));
    await user.clear(screen.getByRole("textbox", { name: m.repositoryDescription() }));
    await user.click(screen.getByRole("button", { name: m.cancel() }));

    expect(
      screen.queryByRole("textbox", { name: m.repositoryDescription() }),
    ).not.toBeInTheDocument();
    expect(descriptionSection().querySelector("p")?.textContent).toBe(description);
    expect(bodies).toEqual([]);
  });

  it("offers no Edit and no menu where the actor may only read the repository", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/repositories/${el9.id}`);

    await screen.findByRole("heading", { level: 1, name: "el9" });
    expect(descriptionSection()).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: m.repositoryDescriptionEdit() }),
    ).not.toBeInTheDocument();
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
});
