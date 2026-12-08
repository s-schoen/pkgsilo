import { expect, fn, waitFor } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { DescriptionSection } from "@/components/description/description-section.tsx";
import { InlineEditError } from "@/components/ui/inline-edit";
import { m } from "@/paraglide/messages.js";

const description = `# Internal

Packages that the team builds for its own servers:

  * nightly, from main
  * stable, from the release tags`;

// What the stories type into the editor, and the server's reason for rejecting it.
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

const meta = preview.meta({
  component: DescriptionSection,
  args: { description, schema, canEdit: false, onSave: fn(async () => {}) },
});

// The description under its heading, as raw text with its line breaks and indentation: Markdown
// isn't rendered.
export const ReadOnly = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { name: m.description() })).toBeInTheDocument();
    const section = canvas.getByRole("region", { name: m.description() });
    await expect(section.querySelector("p")?.textContent).toBe(description);
    await expect(canvas.queryByRole("heading", { name: "Internal" })).not.toBeInTheDocument();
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

// Edit swaps the text for a plain text area with the description, focused; Cancel discards the
// draft.
export const Editing = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.description() });
    await expect(editor).toHaveValue(description);
    await expect(editor).toHaveFocus();

    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.cancel() }));

    await expect(canvas.queryByRole("textbox")).not.toBeInTheDocument();
    const edit = canvas.getByRole("button", { name: m.descriptionEdit() });
    await waitFor(() => expect(edit).toHaveFocus());
    await expect(args.onSave).not.toHaveBeenCalled();
    // Edit again starts from the description, not the discarded draft.
    await userEvent.click(edit);
    await expect(canvas.getByRole("textbox", { name: m.description() })).toHaveValue(description);
  },
});

// Save sends the draft and, once it's saved, ends the edit mode.
export const Saving = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
    await userEvent.type(canvas.getByRole("textbox", { name: m.description() }), text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(args.onSave).toHaveBeenCalledWith(description + text.added);
    await waitFor(() => expect(canvas.queryByRole("textbox")).not.toBeInTheDocument());
  },
});

// An unchanged description isn't sent.
export const Unchanged = meta.story({
  args: { canEdit: true },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(canvas.queryByRole("textbox")).not.toBeInTheDocument();
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// While the save runs, Save shows a spinner and the editor can't change.
export const Pending = meta.story({
  args: { canEdit: true, onSave: fn(async () => new Promise<void>(() => {})) },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.description() });
    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(canvas.getByRole("button", { name: m.descriptionSave() })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await expect(editor).toHaveAttribute("readonly");
    await expect(canvas.getByRole("button", { name: m.cancel() })).toBeDisabled();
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
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionEdit() }));
    const editor = canvas.getByRole("textbox", { name: m.description() });
    await userEvent.type(editor, text.added);
    await userEvent.click(canvas.getByRole("button", { name: m.descriptionSave() }));

    await expect(await canvas.findByRole("alert")).toHaveTextContent(text.serverError);
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveValue(description + text.added);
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
