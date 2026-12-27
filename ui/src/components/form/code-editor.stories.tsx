import { expect } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { CodeEditor } from "@/components/form/code-editor.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";

import type { ComponentProps } from "react";

const schema = z.object({ source: z.string().min(1) });

// A form of one field, since CodeEditor renders a field of useAppForm. It shows the field's value
// below, as the form holds it.
function SourceForm(props: ComponentProps<typeof CodeEditor>) {
  const form = useAppForm({
    defaultValues: { source: "" },
    validators: { onChange: schema },
  });

  return (
    <>
      <form.AppField name="source">{(field) => <field.CodeEditor {...props} />}</form.AppField>
      <form.Subscribe selector={(state) => state.values.source}>
        {(source) => <output>{source}</output>}
      </form.Subscribe>
    </>
  );
}

const meta = preview.meta({
  component: CodeEditor,
  args: { label: "Source" },
  render: (args) => <SourceForm {...args} />,
});

// The user's text becomes the field's value.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.type(await canvas.findByRole("textbox", { name: args.label }), "permit;");

    await expect(canvas.getByRole("status")).toHaveTextContent("permit;");
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// The schema's error shows once the user leaves the field, and describes it.
export const InvalidValue = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const empty = schema.shape.source.safeParse("").error?.issues[0]?.message ?? "";
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "x{Backspace}");
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
    await userEvent.tab();

    await expect(canvas.getByRole("alert")).toHaveTextContent(empty);
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveAccessibleDescription(empty);
  },
});
