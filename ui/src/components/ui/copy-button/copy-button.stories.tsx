import { expect, screen, spyOn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { CopyButton } from "@/components/ui/copy-button";
import { m } from "@/paraglide/messages.js";

import type { MockInstance } from "storybook/test";

const key = "psk_live_7Gq2nW8xRk4vYt1bLm9cZs0d";

// The spy on the clipboard of the story's browser, which records what the button writes.
let writeText: MockInstance<Clipboard["writeText"]>;

const meta = preview.meta({
  component: CopyButton,
  args: { value: key },
  beforeEach: () => {
    writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    return () => {
      writeText.mockRestore();
    };
  },
});

// A click copies the value and confirms it with "Copied", which the tooltip shows and a screen
// reader hears, then the button turns back.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const button = canvas.getByRole("button", { name: m.copy() });

    await userEvent.click(button);

    await expect(writeText).toHaveBeenCalledWith(args.value);
    await expect(await screen.findByRole("tooltip")).toHaveTextContent(m.copied());
    await expect(canvas.getByRole("status")).toHaveTextContent(m.copied());

    await waitFor(
      async () => {
        await expect(canvas.getByRole("status")).toBeEmptyDOMElement();
      },
      { timeout: 3000 },
    );
  },
});

// The keyboard reaches the button and copies with Enter.
export const WithKeyboard = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("button", { name: m.copy() })).toHaveFocus();
    // The keyboard's focus shows the tooltip with the button's name.
    await expect(await screen.findByRole("tooltip")).toHaveTextContent(m.copy());

    await userEvent.keyboard("{Enter}");

    await expect(writeText).toHaveBeenCalledWith(args.value);
    await waitFor(async () => {
      await expect(screen.getByRole("tooltip")).toHaveTextContent(m.copied());
    });
  },
});

// A label says what the button copies.
export const WithLabel = meta.story({
  args: { label: "Copy the API key" },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("button", { name: args.label })).toBeVisible();
  },
});

// A browser that denies the clipboard: the button reports that it couldn't copy.
export const Failed = meta.story({
  beforeEach: () => {
    writeText = spyOn(navigator.clipboard, "writeText").mockRejectedValue(
      new DOMException("Write permission denied.", "NotAllowedError"),
    );
    return () => {
      writeText.mockRestore();
    };
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.copy() }));

    await expect(await screen.findByRole("tooltip")).toHaveTextContent(m.copyFailed());
    await expect(canvas.getByRole("status")).toHaveTextContent(m.copyFailed());
  },
});

export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.copy() }));

    await expect(await screen.findByRole("tooltip")).toHaveTextContent(m.copied());
  },
});

// A disabled button copies nothing.
export const Disabled = meta.story({
  args: { isDisabled: true },
  play: async ({ canvas, userEvent }) => {
    const button = canvas.getByRole("button", { name: m.copy() });

    await userEvent.click(button);

    await expect(button).toBeDisabled();
    await expect(writeText).not.toHaveBeenCalled();
  },
});
