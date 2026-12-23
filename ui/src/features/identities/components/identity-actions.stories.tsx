import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { IdentityActions } from "@/features/identities/components/identity-actions.tsx";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { ComponentType } from "react";

const ada: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
  disabled: false,
};

// A router over a memory history, which the menu needs to leave the page.
function StoryRouter({ story: Story }: { story: ComponentType }) {
  const [router] = useState(() =>
    createRouter({
      routeTree: createRootRoute({
        component: function ActionsStory() {
          return <Story />;
        },
      }),
      history: createMemoryHistory(),
    }),
  );
  return <RouterProvider router={router} />;
}

const meta = preview.meta({
  component: IdentityActions,
  args: {
    identity: ada,
    canDelete: true,
    canDisable: true,
    canEnable: false,
    passwordMode: "reset" as const,
    isSelf: false,
    onDeletingChange: fn(),
  },
  decorators: [(Story) => <StoryRouter story={Story} />],
});

// The menu of an enabled identity: "Disable…" asks first, and says what follows.
export const Enabled = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.identityActions() }));
    const item = await screen.findByRole("menuitem", { name: m.identityDisable() });
    await expect(
      screen.queryByRole("menuitem", { name: m.identityEnable() }),
    ).not.toBeInTheDocument();
    await userEvent.click(item);

    const title = m.identityDisableTitle({ name: "Ada Lovelace" });
    const dialog = await screen.findByRole("alertdialog", { name: title });
    await waitFor(async () => expect(dialog).toBeVisible());
    await expect(screen.getByText(m.identityDisableDescription())).toBeInTheDocument();
  },
});

// The menu of a disabled identity, with "Enable" in the same place.
export const Disabled = meta.story({
  args: { identity: { ...ada, disabled: true }, canDisable: false, canEnable: true },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.identityActions() }));
    const item = await screen.findByRole("menuitem", { name: m.identityEnable() });
    await waitFor(async () => expect(item).toBeVisible());
    await expect(
      screen.queryByRole("menuitem", { name: m.identityDisable() }),
    ).not.toBeInTheDocument();
  },
});

// An actor that may neither disable nor delete the identity, but reset its password.
export const PasswordOnly = meta.story({
  args: { canDelete: false, canDisable: false },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.identityActions() }));
    const item = await screen.findByRole("menuitem", { name: m.identityPasswordReset() });
    await waitFor(async () => expect(item).toBeVisible());
    await expect(screen.getAllByRole("menuitem")).toHaveLength(1);
  },
});

// An actor that may only read the identity has no menu.
export const ReadOnly = meta.story({
  args: { canDelete: false, canDisable: false, passwordMode: undefined },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});
