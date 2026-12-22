import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { ChangeSigningKeyDialog } from "@/features/repositories/components/change-signing-key-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyOption } from "@/features/repositories/utils/repository-signing-key.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

const releases = "00000000-0000-4000-8000-000000000601";
const nightly = "00000000-0000-4000-8000-000000000603";

// Unsigned, then two keys that the actor may link, as signingKeyOptions gives them.
const options: Array<SigningKeyOption> = [
  { id: "unsigned", label: "Unsigned", description: "Clients only read it if they trust it." },
  { id: releases, label: "releases", description: "…0123456789ABCDEF" },
  { id: nightly, label: "nightly", description: "…FEDCBA9876543210" },
];

// The dialog, open at first, and a button that opens it again, as the repository's page does.
function OpenDialog(props: Omit<ComponentProps<typeof ChangeSigningKeyDialog>, "isOpen">) {
  const [isOpen, setOpen] = useState(true);
  return (
    <>
      <Button
        onPress={() => {
          setOpen(true);
        }}
      >
        {text.open}
      </Button>
      <ChangeSigningKeyDialog
        {...props}
        isOpen={isOpen}
        onOpenChange={(open) => {
          setOpen(open);
          props.onOpenChange(open);
        }}
      />
      <Toaster />
    </>
  );
}

// The dialog, once it has faded in.
async function findDialog() {
  const dialog = await screen.findByRole("dialog", { name: m.repositoryChangeSigningKey() });
  await waitFor(async () => {
    await expect(within(dialog).getByText(m.repositorySigningKeyNote())).toBeVisible();
  });
  return dialog;
}

// The select's trigger, whose name holds the picked option.
function trigger(dialog: HTMLElement) {
  return within(dialog).getByRole("button", { name: new RegExp(m.repositorySigningKey()) });
}

// Picks the option with this label in the dialog's select.
async function pick(
  userEvent: { click: (element: Element) => Promise<void> },
  dialog: HTMLElement,
  label: string,
) {
  await userEvent.click(trigger(dialog));
  await userEvent.click(await screen.findByRole("option", { name: new RegExp(`^${label}`) }));
}

const meta = preview.meta({
  component: ChangeSigningKeyDialog,
  args: {
    name: "internal",
    signingKeyId: releases,
    options,
    isOpen: true,
    onOpenChange: fn(),
    onSave: fn(async () => {}),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: () => {
    toastQueue.clear();
  },
});

// A signed repository starts with its key, and the warning says that clients need the new public
// key.
export const Signed = meta.story({
  play: async () => {
    const dialog = await findDialog();
    await expect(trigger(dialog)).toHaveTextContent("releases");
  },
});

// An unsigned repository starts with Unsigned, without the warning about unlinking.
export const Unsigned = meta.story({
  args: { signingKeyId: null },
  play: async () => {
    const dialog = await findDialog();
    await expect(trigger(dialog)).toHaveTextContent("Unsigned");
    await expect(
      within(dialog).queryByText(m.repositorySigningKeyUnlinkWarning()),
    ).not.toBeInTheDocument();
  },
});

// Picking another key saves it; a toast says so, and the dialog closes.
export const SwitchKey = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await findDialog();
    await pick(userEvent, dialog, "nightly");
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenCalledWith(nightly);
    });
    await expect(
      await screen.findByText(m.repositorySigningKeyChanged({ name: "internal" })),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(
        screen.queryByRole("dialog", { name: m.repositoryChangeSigningKey() }),
      ).not.toBeInTheDocument();
    });
  },
});

// Picking Unsigned unlinks the key: it warns that apt refuses the repository then, and saves null.
export const Unlink = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await findDialog();
    await expect(
      within(dialog).queryByText(m.repositorySigningKeyUnlinkWarning()),
    ).not.toBeInTheDocument();
    await pick(userEvent, dialog, "Unsigned");
    await expect(within(dialog).getByText(m.repositorySigningKeyUnlinkWarning())).toBeVisible();
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenCalledWith(null);
    });
    await expect(
      await screen.findByText(m.repositorySigningKeyUnlinked({ name: "internal" })),
    ).toBeVisible();
  },
});

// Save without a change closes the dialog without saving.
export const Unchanged = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await findDialog();
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    await waitFor(async () => {
      await expect(
        screen.queryByRole("dialog", { name: m.repositoryChangeSigningKey() }),
      ).not.toBeInTheDocument();
    });
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// While the key is saved, nothing closes the dialog, Cancel and Escape neither: the key would change
// all the same.
export const Pending = meta.story({
  args: { onSave: fn(() => new Promise<void>(() => {})) },
  play: async ({ args, userEvent }) => {
    const dialog = await findDialog();
    await pick(userEvent, dialog, "nightly");
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    await waitFor(async () => {
      await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    });
    await expect(within(dialog).queryByRole("button", { name: m.close() })).not.toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await expect(args.onOpenChange).not.toHaveBeenCalled();
  },
});

// The API rejects the key, as an expired one: its message shows on the select, and the dialog
// stays.
export const Rejected = meta.story({
  args: {
    onSave: fn(async () => {
      throw new InlineEditError(m.repositorySigningKeyExpired());
    }),
  },
  play: async ({ userEvent }) => {
    const dialog = await findDialog();
    await pick(userEvent, dialog, "nightly");
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.repositoryChangeSigningKeySubmit() }),
    );

    await expect(await within(dialog).findByText(m.repositorySigningKeyExpired())).toBeVisible();
    await expect(
      screen.getByRole("dialog", { name: m.repositoryChangeSigningKey() }),
    ).toBeInTheDocument();
  },
});

// The German texts.
export const German = meta.story({
  globals: { locale: "de" },
});
