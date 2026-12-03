import { expect, fn } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { PageActions } from "@/components/form/page-actions.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const schema = z.object({ name: z.string().min(1) });

// The label of the form's field, where a view passes a message.
const nameLabel = "Name";

// A page's form of one field, since PageActions submits a form of useAppForm.
function PageForm({
  onSubmit,
  ...props
}: ComponentProps<typeof PageActions> & { onSubmit: (name: string) => void }) {
  const form = useAppForm({
    defaultValues: { name: "" },
    validators: { onChange: schema },
    onSubmit: ({ value }) => {
      onSubmit(value.name);
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="page">
        <form.PageActions {...props} />
        <form.AppField name="name">
          {(field) => <field.TextField label={nameLabel} />}
        </form.AppField>
      </form.Form>
    </form.AppForm>
  );
}

const meta = preview.meta({
  component: PageActions,
  args: { submitLabel: "Create", onCancel: fn() },
  render: (args) => <PageForm {...args} onSubmit={submitted} />,
});

const submitted = fn<(name: string) => void>();

// Cancel calls onCancel, without submitting.
export const Cancel = meta.story({
  beforeEach: () => {
    submitted.mockClear();
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.cancel() }));

    await expect(args.onCancel).toHaveBeenCalledOnce();
    await expect(submitted).not.toHaveBeenCalled();
  },
});

// The keyboard reaches Cancel first, then the submit button.
export const CancelByKeyboard = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();

    await expect(canvas.getByRole("button", { name: m.cancel() })).toHaveFocus();
    await userEvent.keyboard("{Enter}");

    await expect(args.onCancel).toHaveBeenCalledOnce();
  },
});

// The submit button submits the page's form.
export const Submit = meta.story({
  beforeEach: () => {
    submitted.mockClear();
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.type(canvas.getByRole("textbox", { name: nameLabel }), "release");
    await userEvent.click(canvas.getByRole("button", { name: args.submitLabel }));

    await expect(submitted).toHaveBeenCalledWith("release");
    await expect(args.onCancel).not.toHaveBeenCalled();
  },
});
