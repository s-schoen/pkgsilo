import { Suspense } from "react";
import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { InlineEditError } from "@/components/ui/inline-edit";
import { PolicySource } from "@/features/policies/components/policy-source.tsx";
import { policySourceSchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";
import { codeEditorProblemTexts, codeEditorText } from "@/test/code-editor.ts";
import { permissions, signedIn } from "@/test/session.ts";

const source = `permit (
  principal in Group::"00000000-0000-4000-8000-000000000101",
  action,
  resource
);

forbid (principal, action == Action::"policy:delete", resource);`;

// What the stories add to the source, and the server's reason for rejecting it.
const text = {
  added: "\nforbid (principal, action, resource);",
  serverError: 'unexpected token "permitt" at line 1',
};

// The keys that put the caret at the end of the text, and those that select all of it.
const keys = { end: "{Control>}{End}{/Control}", all: "{Control>}a{/Control}" };

// More lines than the editor shows at once in the edit mode.
const manyLines = Array.from({ length: 40 }, (_, index) => `// Line ${index + 1}`).join("\n");

// An element inside the editor, by its class of CodeMirror.
function part(editor: HTMLElement, className: "cm-line" | "cm-scroller") {
  const element = editor.closest(".cm-editor")?.querySelector(`.${className}`);
  if (!element) {
    throw new Error(`The editor has no .${className}.`);
  }
  return element;
}

// The height of the editor in lines, with its padding, which is less than one.
function visibleLines(editor: HTMLElement) {
  const line = part(editor, "cm-line").getBoundingClientRect().height;
  return Math.floor(part(editor, "cm-scroller").clientHeight / line);
}

const meta = preview.meta({
  component: PolicySource,
  args: { source, canEdit: false, onSave: fn(async () => {}) },
  // The names of the objects, which the actor may not list here, are in the stories of CedarEditor.
  beforeEach: ({ msw }) => {
    msw.use(...signedIn());
    msw.use(permissions([]));
  },
  // The app has loaded the permissions before the source renders.
  decorators: [
    (Story) => (
      <Suspense>
        <Story />
      </Suspense>
    ),
  ],
});

// The source under its heading, with its line breaks and indentation: the keyboard reaches it, but
// can't change it.
export const ReadOnly = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(
      await canvas.findByRole("heading", { name: m.policySource() }),
    ).toBeInTheDocument();
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(codeEditorText(editor)).toBe(source);
    await expect(
      canvas.queryByRole("button", { name: m.policySourceEdit() }),
    ).not.toBeInTheDocument();

    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await userEvent.keyboard("x");
    await expect(codeEditorText(editor)).toBe(source);
  },
});

// Where the actor may change it, Edit sits next to the heading.
export const Editable = meta.story({
  args: { canEdit: true },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByRole("button", { name: m.policySourceEdit() }),
    ).toBeInTheDocument();
  },
});

// Edit makes the source editable and focuses it; Cancel discards the draft at once, right after
// typing too.
export const Editing = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(codeEditorText(editor)).toBe(source);
    await expect(editor).toHaveFocus();
    await expect(editor).not.toHaveAttribute("aria-readonly");

    await userEvent.keyboard(keys.end);
    await userEvent.paste(text.added);
    await expect(codeEditorText(editor)).toBe(source + text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.cancel() }));

    const discarded = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(codeEditorText(discarded)).toBe(source);
    await expect(discarded).toHaveAttribute("aria-readonly", "true");
    const edit = canvas.getByRole("button", { name: m.policySourceEdit() });
    await waitFor(() => expect(edit).toHaveFocus());
    await expect(args.onSave).not.toHaveBeenCalled();

    // Edit again starts from the source, and undo doesn't bring the discarded draft back.
    await userEvent.click(edit);
    const again = canvas.getByRole("textbox", { name: m.policySource() });
    await waitFor(() => expect(again).toHaveFocus());
    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(codeEditorText(again)).toBe(source);
  },
});

// The text stays where it is on Edit, and the editor gets its fewest lines.
export const EditingInPlace = meta.story({
  args: { canEdit: true, source: "permit (principal, action, resource);" },
  play: async ({ canvas, userEvent }) => {
    const readOnly = await canvas.findByRole("textbox", { name: m.policySource() });
    const before = part(readOnly, "cm-line").getBoundingClientRect();
    await expect(visibleLines(readOnly)).toBe(1);

    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));

    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await waitFor(() => expect(visibleLines(editor)).toBe(8));
    const after = part(editor, "cm-line").getBoundingClientRect();
    await expect([after.top, after.left]).toEqual([before.top, before.left]);
  },
});

// A long source shows every line to read, and scrolls in the edit mode.
export const ManyLines = meta.story({
  args: { canEdit: true, source: manyLines },
  play: async ({ canvas, userEvent }) => {
    const readOnly = await canvas.findByRole("textbox", { name: m.policySource() });
    await waitFor(() => expect(visibleLines(readOnly)).toBe(40));

    await userEvent.click(canvas.getByRole("button", { name: m.policySourceEdit() }));

    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await waitFor(() => expect(visibleLines(editor)).toBe(30));
    const scroller = part(editor, "cm-scroller");
    await expect(scroller.scrollHeight).toBeGreaterThan(scroller.clientHeight);
  },
});

// Save sends the draft and, once it's saved, ends the edit mode.
export const Saving = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    await userEvent.keyboard(keys.end);
    await userEvent.paste(text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(args.onSave).toHaveBeenCalledWith(source + text.added);
    const edit = await canvas.findByRole("button", { name: m.policySourceEdit() });
    await waitFor(() => expect(edit).toHaveFocus());
    await expect(canvas.getByRole("textbox", { name: m.policySource() })).toHaveAttribute(
      "aria-readonly",
      "true",
    );
  },
});

// While the save runs, Save shows a spinner and the editor can't change.
export const Pending = meta.story({
  args: { canEdit: true, onSave: fn(async () => new Promise<void>(() => {})) },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    await userEvent.keyboard(keys.end);
    await userEvent.paste(text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(canvas.getByRole("button", { name: m.policySourceSave() })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await expect(codeEditorText(editor)).toBe(source + text.added);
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
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    await userEvent.keyboard(keys.end);
    await userEvent.paste(text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(await canvas.findByRole("alert")).toHaveTextContent(text.serverError);
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveAccessibleDescription(text.serverError);
    await expect(codeEditorText(editor)).toBe(source + text.added);
  },
});

// The editor's own check never keeps the source from the server, which decides.
export const SavingWithProblem = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    const added = "\nforbid (principal, action);";
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    await userEvent.keyboard(keys.end);
    await userEvent.paste(added);
    const editor = canvas.getByRole("textbox", { name: m.policySource() });
    await waitFor(() => expect(codeEditorProblemTexts(editor, "error")).toEqual([")"]), {
      timeout: 4000,
    });

    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));
    await expect(args.onSave).toHaveBeenCalledWith(source + added);
  },
});

// An empty source isn't sent: the editor says why.
export const Empty = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("button", { name: m.policySourceEdit() }));
    await userEvent.keyboard(`${keys.all}{Backspace}`);
    await userEvent.click(canvas.getByRole("button", { name: m.policySourceSave() }));

    await expect(canvas.getByRole("alert")).toHaveTextContent(
      policySourceSchema.safeParse("").error?.issues[0]?.message ?? "",
    );
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// A line longer than the column scrolls instead of wrapping, with the keyboard too.
export const LongLine = meta.story({
  args: {
    source: `permit (principal == Identity::"00000000-0000-4000-8000-000000000002", action in [Action::"identity:read", Action::"identity:update:displayName", Action::"identity:update:username"], resource);`,
  },
  render: (args) => (
    <div style={{ inlineSize: "20rem" }}>
      <PolicySource {...args} />
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: m.policySource() });
    const scroller = part(editor, "cm-scroller");
    await expect(scroller.scrollLeft).toBe(0);

    await userEvent.tab();
    await userEvent.keyboard("{End}");

    await waitFor(() => expect(scroller.scrollLeft).toBeGreaterThan(0));
  },
});

// The German heading and buttons.
export const German = meta.story({
  args: { canEdit: true },
  globals: { locale: "de" },
});
