import { expect } from "storybook/test";

import preview from "#.storybook/preview";
import { PolicySource } from "@/features/policies/components/policy-source.tsx";
import { m } from "@/paraglide/messages.js";

const source = `permit (
  principal in Group::"00000000-0000-4000-8000-000000000101",
  action,
  resource
);

forbid (principal, action == Action::"policy:delete", resource);`;

const meta = preview.meta({
  component: PolicySource,
  args: { source },
});

// The source under its heading, with its line breaks and indentation.
export const ReadOnly = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { name: m.policySource() })).toBeInTheDocument();
    const block = canvas.getByRole("region", { name: m.policySource() });
    await expect(block.querySelector("code")?.textContent).toBe(source);
  },
});

// A line longer than the column scrolls instead of wrapping.
export const LongLine = meta.story({
  args: {
    source: `permit (principal == Identity::"00000000-0000-4000-8000-000000000002", action in [Action::"identity:read", Action::"identity:update:displayName", Action::"identity:update:username"], resource);`,
  },
});

// The German heading.
export const German = meta.story({
  globals: { locale: "de" },
});
