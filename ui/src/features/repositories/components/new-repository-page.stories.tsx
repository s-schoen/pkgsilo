import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { http, HttpResponse } from "msw";
import { Suspense, useState } from "react";
import { expect, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { NewRepositoryPage } from "@/features/repositories/components/new-repository-page.tsx";
import { repositoryDescriptionSchema } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";
import { codeEditorText, codeEditorVisibleLines } from "@/test/code-editor.ts";
import { permissions, signedIn } from "@/test/session.ts";

const text = { name: "internal", created: "The repository's page." };

// What the page has sent to create a repository.
let created: unknown;

function list(path: string) {
  return http.get(`/api/v1/${path}`, () =>
    HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
  );
}

// The page at its path, in a router of its own, with a stand-in for the page of the new repository.
function StoryRouter() {
  const [router] = useState(() => {
    const rootRoute = createRootRoute({ component: Outlet });
    const newRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "repositories/new",
      component: () => (
        <Suspense>
          <NewRepositoryPage />
        </Suspense>
      ),
    });
    const repositoryRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "repositories/$id",
      component: () => <p>{text.created}</p>,
    });
    return createRouter({
      routeTree: rootRoute.addChildren([newRoute, repositoryRoute]),
      history: createMemoryHistory({ initialEntries: ["/repositories/new"] }),
    });
  });
  return <RouterProvider router={router as never} />;
}

const meta = preview.meta({
  component: NewRepositoryPage,
  parameters: { layout: "fullscreen" },
  render: () => <StoryRouter />,
  beforeEach: ({ msw }) => {
    created = undefined;
    msw.use(
      ...signedIn(),
      list("repositories"),
      list("signing-keys"),
      http.post("/api/v1/repositories", async ({ request }) => {
        created = await request.json();
        return HttpResponse.json(
          { data: { id: "00000000-0000-4000-8000-000000000401", name: text.name, format: "deb" } },
          { status: 201 },
        );
      }),
    );
  },
});

// Enter in the description continues the list and submits nothing, until the user presses Create.
export const WritingADescription = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.type(await canvas.findByLabelText(m.repositoryName()), text.name);
    await userEvent.click(canvas.getByRole("button", { name: new RegExp(m.repositoryFormat()) }));
    await userEvent.click(
      await screen.findByRole("option", { name: new RegExp(`^${m.repositoryFormatDeb()}`) }),
    );
    const editor = canvas.getByRole("textbox", { name: m.repositoryDescription() });
    await expect(editor).toHaveAccessibleDescription(m.markdownEditorHint());
    // The select gives the focus back once its list has closed.
    await waitFor(() => expect(screen.queryByRole("listbox")).not.toBeInTheDocument());
    await userEvent.click(editor);
    await userEvent.keyboard("**Team** packages:{Enter}{Enter}- nightly{Enter}stable");

    const description = "**Team** packages:\n\n- nightly\n- stable";
    await expect(codeEditorText(editor)).toBe(description);
    await expect(created).toBeUndefined();
    await userEvent.click(canvas.getByRole("button", { name: m.repositoryCreate() }));
    await expect(await canvas.findByText(text.created)).toBeVisible();
    await expect(created).toEqual({ name: text.name, format: "deb", description });
  },
});

// The description's editor has at least 6 lines and grows to 20, then it scrolls.
export const LongDescription = meta.story({
  play: async ({ canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: m.repositoryDescription() });
    await waitFor(() => expect(codeEditorVisibleLines(editor)).toBe(6));

    await userEvent.click(editor);
    await userEvent.paste(
      Array.from({ length: 30 }, (_, index) => `- Item ${index + 1}`).join("\n"),
    );
    await waitFor(() => expect(codeEditorVisibleLines(editor)).toBe(20));
  },
});

// A description with a control character, which the API would reject: the error shows below the editor
// once the user leaves it.
export const InvalidDescription = meta.story({
  play: async ({ canvas, userEvent }) => {
    const invalid = "Team\u0007packages";
    const editor = await canvas.findByRole("textbox", { name: m.repositoryDescription() });
    await userEvent.click(editor);
    await userEvent.paste(invalid);
    await userEvent.tab();

    const message = repositoryDescriptionSchema.safeParse(invalid).error?.issues[0]?.message ?? "";
    await expect(await canvas.findByRole("alert")).toHaveTextContent(message);
    await expect(editor).toBeInvalid();
  },
});

// An actor who may not set a description, nor a signing key, has only the name and the format.
export const WithoutDescription = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(permissions(["repository:create:name", "repository:create:format"]));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByLabelText(m.repositoryName())).toBeVisible();
    await expect(
      canvas.queryByRole("textbox", { name: m.repositoryDescription() }),
    ).not.toBeInTheDocument();
  },
});
