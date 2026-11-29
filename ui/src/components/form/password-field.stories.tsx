import { expect } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { PasswordField } from "@/components/form/password-field.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";

import type { ComponentProps } from "react";

const schema = z.object({ password: z.string().min(1) });

// A form of one field, since PasswordField renders a field of useAppForm.
function PasswordForm(props: ComponentProps<typeof PasswordField>) {
  const form = useAppForm({
    defaultValues: { password: "" },
    validators: { onChange: schema },
  });

  return (
    <form.AppField name="password">{(field) => <field.PasswordField {...props} />}</form.AppField>
  );
}

const meta = preview.meta({
  component: PasswordField,
  args: { label: "Password", autoComplete: "new-password" } as const,
  render: (args) => <PasswordForm {...args} />,
});

export const Default = meta.story();

// The schema's error shows once the user leaves the field, and describes the input.
export const InvalidValue = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    // zod's message for the value, in the locale of the story, so that the story doesn't repeat it.
    const empty = schema.shape.password.safeParse("").error?.issues[0]?.message ?? "";
    const input = canvas.getByLabelText(args.label);

    await userEvent.type(input, "a");
    await userEvent.clear(input);
    await userEvent.tab();

    await expect(canvas.getByRole("alert")).toHaveTextContent(empty);
    await expect(input).toBeInvalid();
    await expect(input).toHaveAccessibleDescription(empty);
  },
});
