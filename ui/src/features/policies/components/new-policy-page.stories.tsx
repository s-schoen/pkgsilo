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
import { NewPolicyPage } from "@/features/policies/components/new-policy-page.tsx";
import { m } from "@/paraglide/messages.js";
import { codeEditorHintTexts } from "@/test/code-editor.ts";
import { signedIn } from "@/test/session.ts";

const builders = { id: "00000000-0000-4000-8000-000000000101", name: "Builders" };
const internal = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  allowedActions: ["repository:readDistributions"],
};
const text = { name: "builders pull stable", created: "The policy's page." };

// What the page has sent to create a policy.
let created: unknown;

function list(path: string, data: Array<object>) {
  return http.get(`/api/v1/${path}`, () =>
    HttpResponse.json({ data, pagination: { offset: 0, limit: 100, nextOffset: null } }),
  );
}

// The page at its path, in a router of its own, with a stand-in for the page of the new policy.
function StoryRouter() {
  const [router] = useState(() => {
    const rootRoute = createRootRoute({ component: Outlet });
    const newRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "policies/new",
      component: () => (
        <Suspense>
          <NewPolicyPage />
        </Suspense>
      ),
    });
    const policyRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "policies/$id",
      component: () => <p>{text.created}</p>,
    });
    return createRouter({
      routeTree: rootRoute.addChildren([newRoute, policyRoute]),
      history: createMemoryHistory({ initialEntries: ["/policies/new"] }),
    });
  });
  return <RouterProvider router={router as never} />;
}

// Waits until the list takes keys, which CodeMirror allows only a moment after it opened, and has this
// suggestion selected.
async function findSelected(name: RegExp) {
  await waitFor(() => expect(screen.getByRole("option", { name, selected: true })).toBeVisible());
  await new Promise((resolve) => setTimeout(resolve, 100));
}

const meta = preview.meta({
  component: NewPolicyPage,
  parameters: { layout: "fullscreen" },
  render: () => <StoryRouter />,
  beforeEach: ({ msw }) => {
    created = undefined;
    msw.use(
      ...signedIn(),
      list("groups", [builders]),
      list("identities", []),
      list("repositories", [internal]),
      list("signing-keys", []),
      list("policies", []),
      list(`repositories/${internal.id}/distributions`, [{ name: "stable" }, { name: "testing" }]),
      http.post("/api/v1/policies", async ({ request }) => {
        created = await request.json();
        return HttpResponse.json(
          { data: { id: "00000000-0000-4000-8000-000000000301", name: text.name } },
          { status: 201 },
        );
      }),
    );
  },
});

// A policy for a group, a repository and a distribution, of which the user types only a few letters.
export const WritingWithSuggestions = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.type(await canvas.findByLabelText(m.policyName()), text.name);
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    // Each time, what's typed and the suggestion that Enter then picks.
    const accept = async (suggestion: RegExp) => {
      await findSelected(suggestion);
      await userEvent.keyboard("{Enter}");
    };
    const write = async (typed: string, suggestion: RegExp) => {
      await userEvent.keyboard(typed);
      await accept(suggestion);
    };

    await userEvent.click(editor);
    await write("per", /^permit/);
    await write(" i", /^in$/);
    await write("buil", /Builders/);
    await userEvent.keyboard("{ArrowDown}{End}{ArrowLeft}");
    await write(" =", /^==/);
    await write("pull", /repository:pull/);
    await userEvent.keyboard("{ArrowDown}{End}");
    await write(" =", /^==/);
    // The type, then the object in its quotes.
    await write("Rep", /^Repository/);
    await accept(/internal/);
    await userEvent.keyboard("{Control>}{End}{/Control}{ArrowLeft}");
    await write(" wh", /^when/);
    await write("context.", /distribution/);
    await write(' == "', /stable/);

    await waitFor(() => expect(codeEditorHintTexts(editor)).toEqual(["Builders", "internal"]));
    await userEvent.click(canvas.getByRole("button", { name: m.policyCreate() }));
    await expect(await canvas.findByText(text.created)).toBeVisible();
    await expect(created).toEqual({
      name: text.name,
      source: `permit (
  principal in Group::"${builders.id}",
  action == Action::"repository:pull",
  resource == Repository::"${internal.id}"
) when { context.distribution == "stable" };`,
    });
  },
});
