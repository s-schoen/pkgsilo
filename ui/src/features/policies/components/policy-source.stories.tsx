import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { InlineEditError } from "@/components/ui/inline-edit";
import { PolicySource } from "@/features/policies/components/policy-source.tsx";
import { policySourceSchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

const source = `permit (
  principal in Group::"00000000-0000-4000-8000-000000000101",
  action,
  resource
);

forbid (principal, action == Action::"policy:delete", resource);`;

// What the stories type into the editor, and the server's reason for rejecting it.
const text = {
  added: "\nforbid (principal, action, resource);",
  serverError: 'unexpected token "permitt" at line 1',
};

const meta = preview.meta({
  component: PolicySource,
  args: { source, canEdit: false, onSave: fn(async () => {}) },
});

// The source under its heading, with its line breaks and indentation.
export const ReadOnly = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { name: m.policySource() })).toBeInTheDocument();
    const block = canvas.getByRole("region", { name: m.policySource() });
    await expect(block.querySelector("code")?.textContent).toBe(source);
    await expect(
      canvas.queryByRole("button", { name: m.policySourceEdit() }),
    ).not.toBeInTheDocument();
  },
});

// Where the actor may change it, Edit sits next to the heading.
export const Editable = meta.story({
  args: { canEdit: true },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("button", { name: m.policySourceEdit() })).toBeInTheDocument();
  },
});

// Edit swaps the block for the editor with the source, focused; Cancel discards the draft.
export const Editing = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(editor).toHaveValue(source);
    await expect(editor).toHaveFocus();

    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.cancel() }));

    await expect(canvas.queryByRole("textbox")).not.toBeInTheDocument();
    const edit = canvas.getByRole("button", { name: m.policySourceEdit() });
    await waitFor(() => expect(edit).toHaveFocus());
    await expect(args.onSave).not.toHaveBeenCalled();
    // Edit again starts from the source, not the discarded draft.
    await userEvent.click(edit);
    await expect(canvas.getByRole("textbox", { name: m.policySource() })).toHaveValue(source);
  },
});

// Save sends the draft and, once it's saved, ends the edit mode.
export const Saving = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));
    await userEvent.type(canvas.getByRole("textbox", { name: m.policySource() }), text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(args.onSave).toHaveBeenCalledWith(source + text.added);
    await waitFor(() => expect(canvas.queryByRole("textbox")).not.toBeInTheDocument());
  },
});

// While the save runs, Save shows a spinner and the editor can't change.
export const Pending = meta.story({
  args: { canEdit: true, onSave: fn(async () => new Promise<void>(() => {})) },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(canvas.getByRole("button", { name: m.policySourceSave() })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await expect(editor).toHaveAttribute("readonly");
    await expect(canvas.getByRole("button", { name: m.cancel() })).toBeDisabled();
  },
});

// The server rejects the source: its reason shows under the editor, which keeps the draft.
export const ServerError = meta.story({
  args: {
    canEdit: true,
    onSave: fn(async () => {
      throw new InlineEditError(text.serverError);
    }),
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(await canvas.findByRole("alert")).toHaveTextContent(text.serverError);
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveValue(source + text.added);
  },
});

// An empty source isn't sent: the editor says why.
export const Empty = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));
    await userEvent.clear(canvas.getByRole("textbox", { name: m.policySource() }));
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(canvas.getByRole("alert")).toHaveTextContent(
      policySourceSchema.safeParse("").error?.issues[0]?.message ?? "",
    );
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// A line longer than the column scrolls instead of wrapping.
export const LongLine = meta.story({
  args: {
    source: `permit (principal == Identity::"00000000-0000-4000-8000-000000000002", action in [Action::"identity:read", Action::"identity:update:displayName", Action::"identity:update:username"], resource);`,
  },
});

// The German heading and buttons.
export const German = meta.story({
  args: { canEdit: true },
  globals: { locale: "de" },
});
