import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { IdentityProperties } from "@/features/identities/components/identity-properties.tsx";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

const daysAgo = (days: number) => new Date(Date.now() - days * 24 * 60 * 60 * 1000).toISOString();

const ada: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  disabled: false,
  disabledAt: null,
  createdAt: daysAgo(30),
  updatedAt: daysAgo(3),
};
const disabled: IdentityResponse = { ...ada, disabled: true, disabledAt: daysAgo(3) };

const meta = preview.meta({
  component: IdentityProperties,
  args: { identity: ada, canEditUsername: true, onSaveUsername: fn(async () => {}) },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "20rem" }}>
        <Story />
      </div>
    ),
  ],
});

// An enabled identity, without the row that says since when it's disabled.
export const Enabled = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.username())).toBeVisible();
    await expect(canvas.queryByText(m.identityDisabledAt())).not.toBeInTheDocument();
  },
});

// A disabled identity, with the time since when.
export const Disabled = meta.story({
  args: { identity: disabled },
  play: async ({ canvas }) => {
    const row = canvas.getByText(m.identityDisabledAt()).closest("dt")?.parentElement;
    await expect(row).toHaveTextContent("3 days ago");
  },
});

// A disabled identity whose username the actor may not change.
export const ReadOnly = meta.story({
  args: { identity: disabled, canEditUsername: false },
  play: async ({ canvas }) => {
    await expect(canvas.getByText("ada")).toBeVisible();
    await expect(canvas.getByText(m.identityDisabledAt())).toBeVisible();
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});
