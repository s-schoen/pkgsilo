import { expect } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const schema = z.object({ description: z.string().min(1) });

// A form of one field, since MarkdownEditor renders a field of useAppForm. It shows the field's value
// below, as the form holds it.
function DescriptionForm(props: ComponentProps<typeof MarkdownEditor>) {
  const form = useAppForm({
    defaultValues: { description: "" },
    validators: { onChange: schema },
  });

  return (
    <>
      <form.AppField name="description">{() => <MarkdownEditor {...props} />}</form.AppField>
      <form.Subscribe selector={(state) => state.values.description}>
        {(description) => <output>{description}</output>}
      </form.Subscribe>
    </>
  );
}

const meta = preview.meta({
  component: MarkdownEditor,
  args: { label: "Description" },
  render: (args) => <DescriptionForm {...args} />,
});

// The user's text becomes the field's value.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "**Stable** packages");

    await expect(canvas.getByRole("status")).toHaveTextContent("**Stable** packages");
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
    await expect(editor).toHaveAccessibleDescription(m.markdownEditorHint());
  },
});

// The schema's error shows once the user leaves the field, and describes it together with the hint.
export const InvalidValue = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const empty = schema.shape.description.safeParse("").error?.issues[0]?.message ?? "";
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "x{Backspace}");
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
    await userEvent.tab();

    await expect(canvas.getByRole("alert")).toHaveTextContent(empty);
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveAccessibleDescription(`${m.markdownEditorHint()} ${empty}`);
  },
});
