import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { IdentityPageTitle } from "@/features/identities/components/identity-page-title.tsx";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

const ada: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
  disabled: false,
};
const disabled: IdentityResponse = { ...ada, disabled: true };

const meta = preview.meta({
  component: IdentityPageTitle,
  args: { identity: ada, canEditDisplayName: true, onSaveDisplayName: fn(async () => {}) },
});

// An enabled identity's name, which the user edits in place, without a badge.
export const Enabled = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { level: 1, name: "Ada Lovelace" })).toBeVisible();
    await expect(canvas.queryByText(m.identityDisabled())).not.toBeInTheDocument();
  },
});

// A disabled identity's name, with the badge right after it, which stays while the user edits.
export const Disabled = meta.story({
  args: { identity: disabled },
  play: async ({ canvas, userEvent }) => {
    const heading = canvas.getByRole("heading", { level: 1, name: "Ada Lovelace" });
    const badge = canvas.getByText(m.identityDisabled());
    await expect(badge).toBeVisible();
    const gap = badge.getBoundingClientRect().left - heading.getBoundingClientRect().right;
    await expect(gap).toBeGreaterThanOrEqual(0);
    await expect(gap).toBeLessThan(40);

    await userEvent.click(
      canvas.getByRole("button", { name: m.inlineEditLabel({ label: m.identityDisplayName() }) }),
    );
    const input = canvas.getByRole("textbox", { name: m.identityDisplayName() });
    await expect(input.getBoundingClientRect().width).toBeGreaterThan(300);
    await expect(badge).toBeVisible();
    await userEvent.keyboard("{Escape}");
  },
});

// A disabled identity whose name the actor may not change.
export const ReadOnly = meta.story({
  args: { identity: disabled, canEditDisplayName: false },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { level: 1, name: "Ada Lovelace" })).toBeVisible();
    await expect(canvas.getByText(m.identityDisabled())).toBeVisible();
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});

// An identity of which the actor reads neither the display name nor whether it's disabled.
export const UnreadableFields = meta.story({
  args: { identity: { id: ada.id, username: "ada" } },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { level: 1, name: "ada" })).toBeVisible();
    await expect(canvas.queryByText(m.identityDisabled())).not.toBeInTheDocument();
  },
});

// The badge in German.
export const DisabledGerman = meta.story({
  args: { identity: disabled },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.identityDisabled({}, { locale: "de" }))).toBeVisible();
  },
});
