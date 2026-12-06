import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { Checkbox } from "@/components/ui/checkbox";
import { CheckboxGroup } from "@/components/ui/checkbox-group";

import type { ComponentProps } from "react";

const options = ["stable", "testing", "unstable"];

// The group with a box for each option.
function DistributionGroup(props: Omit<ComponentProps<typeof CheckboxGroup>, "children">) {
  return (
    <CheckboxGroup {...props}>
      {options.map((option) => (
        <Checkbox key={option} value={option}>
          {option}
        </Checkbox>
      ))}
    </CheckboxGroup>
  );
}

const meta = preview.meta({
  component: DistributionGroup,
  args: { label: "Publish into", onChange: fn() },
});

// The group, named by its label, holds the values of the checked boxes.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await expect(canvas.getByRole("group", { name: args.label })).toBeVisible();

    await userEvent.click(canvas.getByRole("checkbox", { name: "stable" }));
    await userEvent.click(canvas.getByRole("checkbox", { name: "unstable" }));

    await expect(args.onChange).toHaveBeenLastCalledWith(["stable", "unstable"]);
  },
});

// Space toggles the focused box.
export const ToggledWithKeyboard = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await userEvent.keyboard(" ");

    await expect(canvas.getByRole("checkbox", { name: "stable" })).toBeChecked();
    await expect(args.onChange).toHaveBeenLastCalledWith(["stable"]);
  },
});

export const Checked = meta.story({
  args: { defaultValue: ["testing"] },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("checkbox", { name: "testing" })).toBeChecked();
    await expect(canvas.getByRole("checkbox", { name: "stable" })).not.toBeChecked();
  },
});

// A hint below the boxes describes the group.
export const WithDescription = meta.story({
  args: { description: "The package goes into each distribution you check." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("group", { name: args.label })).toHaveAccessibleDescription(
      args.description ?? "",
    );
  },
});

export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "This distribution no longer exists." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(canvas.getByRole("group", { name: args.label })).toHaveAccessibleDescription(
      args.errorMessage ?? "",
    );
  },
});

// A disabled group can't be toggled.
export const Disabled = meta.story({
  args: { isDisabled: true },
  play: async ({ canvas }) => {
    for (const checkbox of canvas.getAllByRole("checkbox")) {
      await expect(checkbox).toBeDisabled();
    }
  },
});
