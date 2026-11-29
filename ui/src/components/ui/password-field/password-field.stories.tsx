import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { PasswordField } from "@/components/ui/password-field";
import { m } from "@/paraglide/messages.js";

const meta = preview.meta({
  component: PasswordField,
  args: { label: "New password", onChange: fn() },
});

// The user types the password, which the field hides and reports as it changes.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByLabelText(args.label);

    await userEvent.type(input, "hunter2");

    await expect(input).toHaveAttribute("type", "password");
    await expect(input).toHaveValue("hunter2");
    await expect(args.onChange).toHaveBeenLastCalledWith("hunter2");
  },
});

// The toggle shows the password until it's pressed again.
export const Revealed = meta.story({
  args: { defaultValue: "hunter2" },
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByLabelText(args.label);
    const toggle = canvas.getByRole("button", { name: m.passwordShow() });

    await userEvent.click(toggle);

    await expect(toggle).toHaveAttribute("aria-pressed", "true");
    await expect(input).toHaveAttribute("type", "text");
    await expect(input).toHaveValue("hunter2");

    await userEvent.click(toggle);

    await expect(toggle).toHaveAttribute("aria-pressed", "false");
    await expect(input).toHaveAttribute("type", "password");
  },
});

// The keyboard reaches the input, then the toggle, which Space presses.
export const WithKeyboard = meta.story({
  args: { defaultValue: "hunter2" },
  play: async ({ args, canvas, userEvent }) => {
    const input = canvas.getByLabelText(args.label);
    const toggle = canvas.getByRole("button", { name: m.passwordShow() });

    await userEvent.tab();
    await expect(input).toHaveFocus();
    await userEvent.tab();
    await expect(toggle).toHaveFocus();
    await userEvent.keyboard(" ");

    await expect(input).toHaveAttribute("type", "text");
  },
});

// A hint below the input describes it.
export const WithDescription = meta.story({
  args: { description: "Use one that you don't use anywhere else." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByLabelText(args.label)).toHaveAccessibleDescription(
      args.description ?? "",
    );
  },
});

// An invalid field shows its error, which describes the input and is announced.
export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "The current password is wrong.", defaultValue: "x" },
  play: async ({ args, canvas }) => {
    const input = canvas.getByLabelText(args.label);

    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(input).toBeInvalid();
    await expect(input).toHaveAccessibleDescription(args.errorMessage ?? "");
  },
});

// A disabled field can't be changed or revealed.
export const Disabled = meta.story({
  args: { isDisabled: true, defaultValue: "hunter2" },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByLabelText(args.label)).toBeDisabled();
    await expect(canvas.getByRole("button", { name: m.passwordShow() })).toBeDisabled();
  },
});

// The toggle's name in German.
export const German = meta.story({
  args: { label: "Neues Passwort" },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("button", { name: m.passwordShow({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
