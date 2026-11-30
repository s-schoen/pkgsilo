import { useState } from "react";
import { expect, fn, waitFor } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const schema = z.string().min(3);

const text = {
  label: "Name",
  value: "builders",
  changed: "release-builders",
};

// The field with its value in state, as a collection holds it: a save changes it.
function SavedField({ onSave, ...props }: ComponentProps<typeof InlineTextFieldForm>) {
  const [value, setValue] = useState(props.value);

  return (
    <InlineTextFieldForm
      {...props}
      value={value}
      onSave={async (next) => {
        await onSave(next);
        setValue(next);
      }}
    />
  );
}

const meta = preview.meta({
  component: InlineTextFieldForm,
  args: { value: text.value, schema, label: text.label, onSave: fn(async () => {}) },
  render: (args) => <SavedField {...args} />,
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "20rem" }}>
        <Story />
      </div>
    ),
  ],
});

// The value, saved with Enter.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const name = m.inlineEditLabel({ label: args.label });

    await userEvent.click(canvas.getByRole("button", { name }));
    // The editor takes the focus once it has rendered.
    await waitFor(() => expect(canvas.getByRole("textbox", { name: args.label })).toHaveFocus());
    await userEvent.clear(canvas.getByRole("textbox", { name: args.label }));
    await userEvent.keyboard(`${text.changed}{Enter}`);

    await expect(args.onSave).toHaveBeenCalledOnce();
    await expect(args.onSave).toHaveBeenCalledWith(text.changed);
    await expect(canvas.getByText(text.changed)).toBeVisible();
  },
});

// As a details page's title.
export const Title = meta.story({
  args: { variant: "title" },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("heading", { level: 1, name: text.value })).toBeVisible();
  },
});

// The schema's error keeps the editor and saves nothing.
export const InvalidValue = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    // zod's message for the value, in the locale of the story, so that the story doesn't repeat it.
    const tooShort = schema.safeParse("ab").error?.issues[0]?.message ?? "";

    await userEvent.click(
      canvas.getByRole("button", { name: m.inlineEditLabel({ label: args.label }) }),
    );
    await waitFor(() => expect(canvas.getByRole("textbox", { name: args.label })).toHaveFocus());
    await userEvent.clear(canvas.getByRole("textbox", { name: args.label }));
    await userEvent.keyboard("ab{Enter}");

    await expect(canvas.getByRole("alert")).toHaveTextContent(tooShort);
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// Plain text, for a field that the actor may not update.
export const ReadOnly = meta.story({
  args: { isReadOnly: true },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByText(text.value)).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.inlineEditLabel({ label: args.label }) }),
    ).not.toBeInTheDocument();
  },
});
