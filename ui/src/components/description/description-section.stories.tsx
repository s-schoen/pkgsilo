import { useState } from "react";
import { expect, fn, waitFor, within } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { DescriptionSection } from "@/components/description/description-section.tsx";
import { InlineEditError } from "@/components/ui/inline-edit";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";

import type { ComponentProps } from "react";

const description = `# Internal

Packages that the team builds for its **own** servers, see the [handbook](https://example.org/handbook):

- nightly, from main
- stable, from the release tags`;

// What the stories add in the editor, and the server's reason for rejecting it.
const text = {
  added: "\n\nPublished by CI.",
  serverError: "The server rejects this description.",
  invalid: "Use no control characters.",
};

// The rules of a description in the stories: no control characters other than tabs and line
// breaks, as the API's descriptions.
const schema = z.string().refine((value) => !/[^\P{Cc}\t\n\r]/u.test(value), {
  error: () => text.invalid,
});

// What the helpers below use of the canvas and the user.
type StoryCanvas = Pick<ReturnType<typeof within>, "getByRole" | "findByRole">;
type StoryUser = {
  click: (element: Element) => Promise<void>;
  keyboard: (keys: string) => Promise<unknown>;
  paste: (text: string) => Promise<void>;
};

// Presses Edit and returns the editor, once it has loaded and has the focus.
async function openEditor(canvas: StoryCanvas, userEvent: StoryUser) {
  await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
  const editor = await canvas.findByRole("textbox", { name: m.description() });
  await waitFor(() => expect(editor).toHaveFocus());
  return editor;
}

// Adds the text at the end of the editor, which has the focus.
async function append(userEvent: StoryUser, added: string) {
  await userEvent.keyboard("{Control>}{End}{/Control}");
  await userEvent.paste(added);
}

// How many lines the editor's box shows, without its padding.
function visibleLines(editor: HTMLElement) {
  const scroller = editor.closest(".cm-scroller");
  const line = editor.querySelector(".cm-line");
  if (!scroller || !line) {
    throw new Error("The editor has no lines yet.");
  }
  return Math.floor(scroller.clientHeight / line.getBoundingClientRect().height);
}

const meta = preview.meta({
  component: DescriptionSection,
  args: { description, schema, canEdit: false, onSave: fn(async () => {}) },
});

// The description under its heading, rendered as Markdown.
export const ReadOnly = meta.story({
  play: async ({ canvas }) => {
    const section = within(canvas.getByRole("region", { name: m.description() }));
    await expect(section.getByRole("heading", { level: 2, name: m.description() })).toBeVisible();
    await expect(section.getByRole("heading", { level: 3, name: "Internal" })).toBeVisible();
    await expect(section.getAllByRole("listitem")).toHaveLength(2);
    await expect(section.getByRole("link", { name: "handbook" })).toHaveAttribute(
      "href",
      "https://example.org/handbook",
    );
    await expect(
      canvas.queryByRole("button", { name: m.descriptionEdit() }),
    ).not.toBeInTheDocument();
  },
});

// An object without a description says so.
export const NoDescription = meta.story({
  args: { description: "" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.descriptionEmpty())).toBeInTheDocument();
  },
});

// Where the actor may change it, Edit sits next to the heading.
export const Editable = meta.story({
  args: { canEdit: true },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("button", { name: m.descriptionEdit() })).toBeInTheDocument();
  },
});

// Edit swaps the text for the Markdown editor with the description, focused; Cancel discards the
// draft.
export const Editing = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await expect(codeEditorText(editor)).toBe(description);
    await expect(editor).toHaveAccessibleDescription(m.markdownEditorHint());
    await expect(canvas.queryByRole("link", { name: "handbook" })).not.toBeInTheDocument();

    await append(userEvent, text.added);
    await expect(codeEditorText(editor)).toBe(description + text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.cancel() }));

    await expect(canvas.queryByRole("textbox")).not.toBeInTheDocument();
    const edit = canvas.getByRole("button", { name: m.descriptionEdit() });
    await waitFor(() => expect(edit).toHaveFocus());
    await expect(args.onSave).not.toHaveBeenCalled();
    // Edit again starts from the description, not the discarded draft.
    await expect(codeEditorText(await openEditor(canvas, userEvent))).toBe(description);
  },
});

// The editor has at least 4 lines.
export const FewLines = meta.story({
  args: { canEdit: true, description: "Nightly builds." },
  play: async ({ canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await waitFor(() => expect(visibleLines(editor)).toBe(4));
  },
});

// It grows to 20 lines, then it scrolls.
export const ManyLines = meta.story({
  args: {
    canEdit: true,
    description: Array.from({ length: 30 }, (_, index) => `- Item ${index + 1}`).join("\n"),
  },
  play: async ({ canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await waitFor(() => expect(visibleLines(editor)).toBe(20));
  },
});

// Save sends the draft and, once it's saved, ends the edit mode.
export const Saving = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await openEditor(canvas, userEvent);
    await append(userEvent, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(args.onSave).toHaveBeenCalledWith(description + text.added);
    await waitFor(() => expect(canvas.queryByRole("textbox")).not.toBeInTheDocument());
  },
});

// An unchanged description isn't sent.
export const Unchanged = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await openEditor(canvas, userEvent);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(canvas.queryByRole("textbox")).not.toBeInTheDocument();
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// While the save runs, Save shows a spinner and the editor can't change.
export const Pending = meta.story({
  args: { canEdit: true, onSave: fn(async () => new Promise<void>(() => {})) },
  play: async ({ canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await append(userEvent, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(canvas.getByRole("button", { name: m.descriptionSave() })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await expect(canvas.getByRole("button", { name: m.cancel() })).toBeDisabled();

    await userEvent.click(editor);
    await userEvent.keyboard("x");
    await expect(codeEditorText(editor)).toBe(description + text.added);
  },
});

// The description breaks the rules: the message shows under the editor, and nothing is sent.
export const Invalid = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await append(userEvent, "\u0007");
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(await canvas.findByRole("alert")).toHaveTextContent(text.invalid);
    await expect(editor).toBeInvalid();
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// The server rejects the description: the message shows under the editor, which keeps the draft.
export const ServerError = meta.story({
  args: {
    canEdit: true,
    onSave: fn(async () => {
      throw new InlineEditError(text.serverError);
    }),
  },
  play: async ({ canvas, userEvent }) => {
    const editor = await openEditor(canvas, userEvent);
    await append(userEvent, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(await canvas.findByRole("alert")).toHaveTextContent(text.serverError);
    await expect(editor).toBeInvalid();
    await expect(codeEditorText(editor)).toBe(description + text.added);
  },
});

// Loses the permission to edit with the first save, as after a denied one.
function LosingPermissionDemo(props: ComponentProps<typeof DescriptionSection>) {
  const [canEdit, setCanEdit] = useState(true);
  return (
    <DescriptionSection
      {...props}
      canEdit={canEdit}
      onSave={async () => {
        setCanEdit(false);
        throw new Error("Denied.");
      }}
    />
  );
}

// Once the actor may no longer change the description, the edit mode ends.
export const LosingPermission = meta.story({
  render: (args) => <LosingPermissionDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await openEditor(canvas, userEvent);
    await append(userEvent, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await waitFor(() => expect(canvas.queryByRole("textbox")).not.toBeInTheDocument());
    await expect(canvas.getByRole("heading", { level: 3, name: "Internal" })).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.descriptionEdit() }),
    ).not.toBeInTheDocument();
  },
});

const tooDeep = `${">".repeat(3000)} Internal`;

// A description that can't be rendered, since it's nested too deeply, shows as it is, and Edit still
// opens it.
export const TooDeep = meta.story({
  args: { canEdit: true, description: tooDeep },
  play: async ({ args, canvas, userEvent }) => {
    await expect(canvas.getByText(tooDeep)).toBeVisible();

    await openEditor(canvas, userEvent);
    await userEvent.keyboard("{Control>}a{/Control}{Backspace}");
    await userEvent.paste("Internal");
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));
    await expect(args.onSave).toHaveBeenCalledWith("Internal");
  },
});

// A long line without spaces, such as a URL, wraps instead of widening the page.
export const LongLine = meta.story({
  args: {
    description: `See https://packages.example.com/${"internal/".repeat(20)}README for the setup.`,
  },
});

// The German heading and buttons.
export const German = meta.story({
  args: { canEdit: true },
  globals: { locale: "de" },
});
