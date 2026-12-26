import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { NumberField } from "@/components/ui/number-field";

const meta = preview.meta({
  component: NumberField,
  args: {
    label: "Count",
    defaultValue: 3,
    minValue: 0,
    maxValue: 5000,
    step: 1,
    formatOptions: { maximumFractionDigits: 0 },
    onChange: fn(),
  },
});

// The user types the number, which counts once they leave the field, in the format of the locale.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.clear(input);
    await userEvent.type(input, "1200");
    await userEvent.tab();

    await expect(input).toHaveValue("1,200");
    await expect(args.onChange).toHaveBeenLastCalledWith(1200);
  },
});

// The buttons step the number, down to the smallest, where the button is disabled.
export const Stepped = meta.story({
  args: { defaultValue: 1 },
  play: async ({ args, canvas, userEvent }) => {
    const decrease = canvas.getByRole("button", { name: `Decrease ${args.label}` });

    await userEvent.click(canvas.getByRole("button", { name: `Increase ${args.label}` }));
    await expect(args.onChange).toHaveBeenLastCalledWith(2);

    await userEvent.click(decrease);
    await userEvent.click(decrease);
    await expect(args.onChange).toHaveBeenLastCalledWith(0);
    await expect(decrease).toBeDisabled();
  },
});

// The keyboard reaches the input, whose focus shows the ring, and the arrow keys step the number.
export const SteppedWithKeyboard = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveFocus();
    await expect(canvas.getByRole("group")).toHaveAttribute("data-focus-within");

    await userEvent.keyboard("{ArrowUp}{ArrowUp}{ArrowDown}");

    await expect(args.onChange).toHaveBeenLastCalledWith(4);
  },
});

// Without negative numbers and fractions, the field takes neither a minus nor a decimal separator.
export const WholeNumbersOnly = meta.story({
  args: { defaultValue: undefined },
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.type(input, "-2.5");
    await expect(input).toHaveValue("25");
    await userEvent.tab();
    await expect(args.onChange).toHaveBeenLastCalledWith(25);
  },
});

// A number past the largest one becomes the largest once the user leaves the field.
export const PastTheLargest = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.clear(input);
    await userEvent.type(input, "9999");
    await userEvent.tab();

    await expect(input).toHaveValue("5,000");
    await expect(args.onChange).toHaveBeenLastCalledWith(5000);
  },
});

// An emptied field's value is NaN.
export const Emptied = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await userEvent.clear(input);
    await userEvent.tab();

    await expect(input).toHaveValue("");
    await expect(args.onChange).toHaveBeenLastCalledWith(NaN);
  },
});

// A hint below the box describes the input.
export const WithDescription = meta.story({
  args: { description: "0 for no limit." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveAccessibleDescription(
      args.description ?? "",
    );
  },
});

// An invalid field shows its error, which describes the input and is announced.
export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "Enter an even number." },
  play: async ({ args, canvas }) => {
    const input = canvas.getByRole("textbox", { name: args.label });

    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(input).toBeInvalid();
    await expect(input).toHaveAccessibleDescription(args.errorMessage ?? "");
    await expect(canvas.getByRole("group")).toHaveAttribute("data-invalid");
  },
});

// A disabled field can't be typed into or stepped.
export const Disabled = meta.story({
  args: { isDisabled: true },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toBeDisabled();
    for (const button of canvas.getAllByRole("button")) {
      await expect(button).toBeDisabled();
    }
  },
});

// In German, the number and the names of the buttons follow the locale.
export const German = meta.story({
  globals: { locale: "de" },
  args: { label: "Anzahl", defaultValue: 1200 },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveValue("1.200");
    await expect(canvas.getByRole("button", { name: `erhöhen ${args.label}` })).toBeVisible();
  },
});
