import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { TextArea } from "@/components/ui/text-field";

const meta = preview.meta({
  component: TextArea,
  args: { label: "Source", onChange: fn() },
});

// The user types several lines, such as a policy's source.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const textArea = canvas.getByRole("textbox", { name: args.label });

    await userEvent.type(textArea, "permit (\n  principal,\n);");

    await expect(textArea).toHaveValue("permit (\n  principal,\n);");
    await expect(args.onChange).toHaveBeenLastCalledWith("permit (\n  principal,\n);");
  },
});

// The height follows rows.
export const Rows = meta.story({
  args: { rows: 8 },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveAttribute("rows", "8");
  },
});

// Code in the monospace font, such as a policy's Cedar source, without the spellcheck and without a
// phone's keyboard capitalizing or correcting it.
export const Code = meta.story({
  args: {
    variant: "code",
    defaultValue: 'permit (\n  principal in Group::"admins",\n  action,\n  resource\n);',
    rows: 6,
  },
  play: async ({ args, canvas }) => {
    const textArea = canvas.getByRole("textbox", { name: args.label });

    await expect(textArea).toHaveAttribute("spellcheck", "false");
    await expect(textArea).toHaveAttribute("autocapitalize", "off");
    await expect(textArea).toHaveAttribute("autocorrect", "off");
  },
});

// The label names the text area without showing, where a heading shows the name already.
export const LabelHidden = meta.story({
  args: { isLabelHidden: true },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toBeInTheDocument();
    await expect(canvas.queryByText(args.label)).not.toBeInTheDocument();
  },
});

// A caller's aria-label reaches the text area, which React Aria names by it and the label.
export const AriaLabel = meta.story({
  args: { "aria-label": "Policy admins" },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox")).toHaveAttribute(
      "aria-label",
      args["aria-label"] ?? "",
    );
  },
});

export const WithDescription = meta.story({
  args: { description: "The policy in Cedar." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveAccessibleDescription(
      args.description ?? "",
    );
  },
});

// An invalid text area shows its error, which describes it.
export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "The source doesn't parse." },
  play: async ({ args, canvas }) => {
    const textArea = canvas.getByRole("textbox", { name: args.label });

    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(textArea).toBeInvalid();
  },
});

export const Disabled = meta.story({
  args: { isDisabled: true, defaultValue: "permit (principal, action, resource);" },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toBeDisabled();
  },
});
