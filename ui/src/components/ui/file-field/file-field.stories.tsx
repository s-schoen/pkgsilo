import { useState } from "react";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { FileField } from "@/components/ui/file-field";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const file = new File(["!<arch>\n"], "hello_2.10-3_amd64.deb", {
  type: "application/vnd.debian.binary-package",
});

// The field with its own state, as a form holds it.
function StatefulFileField(props: ComponentProps<typeof FileField>) {
  const [value, setValue] = useState(props.value);
  return (
    <FileField
      {...props}
      value={value}
      onChange={(next) => {
        setValue(next);
        props.onChange(next);
      }}
    />
  );
}

const meta = preview.meta({
  component: FileField,
  args: {
    label: "Package file",
    acceptedFileTypes: [".deb"],
    value: null,
    onChange: fn(),
  },
  render: (args) => <StatefulFileField {...args} />,
});

// The button, named by the label, opens the picker; the chosen file's name shows next to it.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const button = canvas.getByRole("button", { name: `${args.label} ${m.fileFieldChoose()}` });
    await expect(button).toHaveAccessibleDescription(m.fileFieldEmpty());

    await userEvent.upload(canvas.getByLabelText(args.label, { selector: "input" }), file);

    await expect(args.onChange).toHaveBeenCalledWith(file);
    await expect(button).toHaveAccessibleDescription(file.name);
  },
});

// A chosen file.
export const WithFile = meta.story({
  args: { value: file },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(file.name)).toBeVisible();
  },
});

// A hint below the button describes it.
export const WithDescription = meta.story({
  args: { description: "A .deb package." },
  play: async ({ args, canvas }) => {
    await expect(
      canvas.getByRole("button", { name: `${args.label} ${m.fileFieldChoose()}` }),
    ).toHaveAccessibleDescription(`${m.fileFieldEmpty()} ${args.description ?? ""}`);
  },
});

export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "Choose a package file." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(
      canvas.getByRole("button", { name: `${args.label} ${m.fileFieldChoose()}` }),
    ).toHaveAccessibleDescription(`${m.fileFieldEmpty()} ${args.errorMessage ?? ""}`);
  },
});

export const Disabled = meta.story({
  args: { isDisabled: true },
  play: async ({ args, canvas }) => {
    await expect(
      canvas.getByRole("button", { name: `${args.label} ${m.fileFieldChoose()}` }),
    ).toBeDisabled();
  },
});

// In German, the button's own texts.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.fileFieldEmpty({}, { locale: "de" }))).toBeVisible();
  },
});
