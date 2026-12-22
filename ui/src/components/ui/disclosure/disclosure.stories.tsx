import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { Disclosure } from "@/components/ui/disclosure";

const text = { content: "internal-el9 and third-party" };

const meta = preview.meta({
  component: Disclosure,
  args: {
    title: "2 repositories are unsigned",
    children: text.content,
    onExpandedChange: fn(),
  },
});

// Collapsed at first: a click shows the content, and another one hides it.
export const Collapsed = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const trigger = canvas.getByRole("button", { name: args.title });
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
    await expect(canvas.getByText(text.content)).not.toBeVisible();

    await userEvent.click(trigger);
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    await expect(args.onExpandedChange).toHaveBeenLastCalledWith(true);
    await expect(canvas.getByText(text.content)).toBeVisible();

    await userEvent.click(trigger);
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
    await waitFor(async () => {
      await expect(canvas.getByText(text.content)).not.toBeVisible();
    });
  },
});

// Expanded from the start.
export const Expanded = meta.story({
  args: { defaultExpanded: true },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(text.content)).toBeVisible();
  },
});

// The keyboard expands it too.
export const Keyboard = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("button", { name: args.title })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(canvas.getByText(text.content)).toBeVisible();
  },
});

// A disabled one stays as it is.
export const Disabled = meta.story({
  args: { isDisabled: true },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("button", { name: args.title })).toBeDisabled();
  },
});
