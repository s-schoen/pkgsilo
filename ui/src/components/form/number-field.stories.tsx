import { expect, fn, waitFor } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { NumberField } from "@/components/form/number-field.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";

import type { ComponentProps } from "react";

const schema = z.object({ count: z.int().min(1) });

const text = { submit: "Save" };

const onSubmit = fn();

// A form of one number field, which must have a number.
function CountForm(props: ComponentProps<typeof NumberField>) {
  const defaultValues: { count: number | null } = { count: 3 };
  const form = useAppForm({
    defaultValues,
    validators: { onChange: schema },
    onSubmit: ({ value }) => {
      onSubmit(value);
    },
  });

  return (
    <form.AppForm>
      <form.Form>
        <form.AppField name="count">{(field) => <field.NumberField {...props} />}</form.AppField>
        <form.SubmitButton label={text.submit} />
      </form.Form>
    </form.AppForm>
  );
}

const meta = preview.meta({
  component: NumberField,
  args: { label: "Count" },
  render: (args) => <CountForm {...args} />,
  beforeEach: () => {
    onSubmit.mockClear();
  },
});

// Enter submits the number that the user has just typed, without leaving the field first.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.clear(input);
    await userEvent.type(input, "12{Enter}");

    await waitFor(async () => {
      await expect(onSubmit).toHaveBeenCalledWith({ count: 12 });
    });
  },
});

// An empty field holds null, whose error shows once the user leaves the field.
export const InvalidWhenEmpty = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    // zod's message for the value, in the locale of the story, so that the story doesn't repeat it.
    const missing = schema.shape.count.safeParse(null).error?.issues[0]?.message ?? "";
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.clear(input);
    await userEvent.tab();

    await expect(canvas.getByRole("alert")).toHaveTextContent(missing);
    await expect(input).toBeInvalid();
    await expect(input).toHaveAccessibleDescription(missing);
  },
});
