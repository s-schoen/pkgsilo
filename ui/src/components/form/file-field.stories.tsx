import { expect } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { FileField } from "@/components/form/file-field.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const schema = z.object({
  file: z
    .instanceof(File)
    .nullable()
    .refine((file) => file !== null, { error: "Choose a file." }),
});

const uploadLabel = "Upload";

// A form of one file, which must be chosen.
function UploadForm(props: ComponentProps<typeof FileField>) {
  const form = useAppForm({
    defaultValues: { file: null as File | null },
    validators: { onChange: schema, onSubmit: schema },
  });

  return (
    <form.AppForm>
      <form.Form>
        <form.AppField name="file">{(field) => <field.FileField {...props} />}</form.AppField>
        <form.SubmitButton label={uploadLabel} />
      </form.Form>
    </form.AppForm>
  );
}

const meta = preview.meta({
  component: FileField,
  args: { label: "Package file", acceptedFileTypes: [".deb"] },
  render: (args) => <UploadForm {...args} />,
});

// A chosen file shows its name, and the form takes it.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const file = new File(["!<arch>\n"], "hello_2.10-3_amd64.deb");

    await userEvent.upload(canvas.getByLabelText(args.label, { selector: "input" }), file);

    await expect(canvas.getByText(file.name)).toBeVisible();
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// Submitting without a file shows the schema's error under the button.
export const InvalidOnSubmit = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const missing = schema.shape.file.safeParse(null).error?.issues[0]?.message ?? "";

    await userEvent.click(canvas.getByRole("button", { name: uploadLabel }));

    await expect(canvas.getByRole("alert")).toHaveTextContent(missing);
    await expect(
      canvas.getByRole("button", { name: `${args.label} ${m.fileFieldChoose()}` }),
    ).toHaveAccessibleDescription(`${m.fileFieldEmpty()} ${missing}`);
  },
});
