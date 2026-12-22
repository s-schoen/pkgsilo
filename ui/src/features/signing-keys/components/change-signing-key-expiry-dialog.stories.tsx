import { getLocalTimeZone, today } from "@internationalized/date";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { ChangeSigningKeyExpiryDialog } from "@/features/signing-keys/components/change-signing-key-expiry-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { CalendarDate } from "@internationalized/date";
import type { ComponentProps } from "react";

const text = { open: "Open" };

// The dialog, open at first, and a button that opens it again, as the key's page does.
function OpenDialog(props: Omit<ComponentProps<typeof ChangeSigningKeyExpiryDialog>, "isOpen">) {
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
      <ChangeSigningKeyExpiryDialog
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

// Types the day into the date picker's segments: month, day, year in English.
async function typeDay(
  userEvent: {
    click: (element: Element) => Promise<void>;
    keyboard: (text: string) => Promise<void>;
  },
  day: CalendarDate,
) {
  const picker = screen.getByRole("group", { name: m.signingKeyNewExpiresOn() });
  const [month] = within(picker).getAllByRole("spinbutton");
  await userEvent.click(month);
  const pad = (value: number) => String(value).padStart(2, "0");
  await userEvent.keyboard(`${pad(day.month)}${pad(day.day)}${String(day.year)}`);
}

// A day at noon UTC, so that its local day is the same in every test's time zone that matters.
const in2099 = "2099-12-31T12:00:00Z";

const meta = preview.meta({
  component: ChangeSigningKeyExpiryDialog,
  args: {
    name: "releases",
    expiresAt: null,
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

// A key that never expires: Never expires is checked, the day hidden, and the note says that
// clients need the refreshed public key.
export const NeverExpiring = meta.story({
  play: async () => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    // The dialog fades in.
    await waitFor(async () => {
      await expect(within(dialog).getByText(m.signingKeyExpiryNote())).toBeVisible();
    });
    await expect(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    ).toBeChecked();
    await expect(
      within(dialog).queryByRole("group", { name: m.signingKeyNewExpiresOn() }),
    ).not.toBeInTheDocument();
  },
});

// A key that expires starts with its day.
export const Expiring = meta.story({
  args: { expiresAt: in2099 },
  play: async () => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await expect(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    ).not.toBeChecked();
    const picker = within(dialog).getByRole("group", { name: m.signingKeyNewExpiresOn() });
    await expect(picker).toHaveTextContent("2099");
  },
});

// Unchecking Never expires asks for a day after today; once picked, Save saves its start, a toast
// says so, and the dialog closes.
export const PickADay = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    const day = today(getLocalTimeZone()).add({ days: 7 });
    await typeDay(userEvent, day);
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenCalledWith(day.toDate(getLocalTimeZone()).toISOString());
    });
    await expect(
      await screen.findByText(m.signingKeyExpiryChanged({ name: "releases" })),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(
        screen.queryByRole("dialog", { name: m.signingKeyChangeExpiry() }),
      ).not.toBeInTheDocument();
    });
  },
});

// Today is too early.
export const PastDay = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await typeDay(userEvent, today(getLocalTimeZone()));
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await expect(await within(dialog).findByText(m.signingKeyExpiresOnPast())).toBeVisible();
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// Without Never expires, a day is required: Save is disabled until there's one, and the field says
// so once the user leaves it.
export const NoDay = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await expect(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    ).toBeDisabled();

    const picker = within(dialog).getByRole("group", { name: m.signingKeyNewExpiresOn() });
    const [month] = within(picker).getAllByRole("spinbutton");
    await userEvent.click(month);
    await userEvent.click(within(dialog).getByText(m.signingKeyExpiryNote()));

    await expect(await within(dialog).findByText(m.signingKeyExpiresOnRequired())).toBeVisible();
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// Checking Never expires on a key that expires saves null.
export const ToNever = meta.story({
  args: { expiresAt: in2099 },
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenCalledWith(null);
    });
  },
});

// An expired key can be set to never expire, whatever its past day.
export const ExpiredToNever = meta.story({
  args: { expiresAt: "2026-06-30T12:00:00Z" },
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    const save = within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() });
    await expect(save).toBeEnabled();
    await userEvent.click(save);

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenCalledWith(null);
    });
  },
});

// The API refuses Never expires, as for a key whose primary private key pkgsilo doesn't hold: its
// message shows on the checkbox, since the day is hidden. Unchecking it clears the message.
export const NeverRejected = meta.story({
  args: {
    expiresAt: in2099,
    onSave: fn(async () => {
      throw new InlineEditError(m.signingKeyExpiryUnchangeable());
    }),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    const never = within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() });
    await userEvent.click(never);
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await expect(await within(dialog).findByText(m.signingKeyExpiryUnchangeable())).toBeVisible();

    await userEvent.click(never);
    await waitFor(async () => {
      await expect(
        within(dialog).queryByText(m.signingKeyExpiryUnchangeable()),
      ).not.toBeInTheDocument();
    });
    await expect(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    ).toBeEnabled();
  },
});

// A day that the API rejected doesn't keep the user from choosing Never expires instead.
export const NeverAfterRejectedDay = meta.story({
  args: {
    expiresAt: in2099,
    onSave: fn(async (expiresAt: string | null) => {
      if (expiresAt !== null) {
        throw new InlineEditError(m.signingKeyExpiresOnPast());
      }
    }),
  },
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    const save = within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() });
    await typeDay(userEvent, today(getLocalTimeZone()).add({ days: 2 }));
    await userEvent.click(save);
    await expect(await within(dialog).findByText(m.signingKeyExpiresOnPast())).toBeVisible();

    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await waitFor(async () => {
      await expect(save).toBeEnabled();
    });
    await userEvent.click(save);

    await waitFor(async () => {
      await expect(args.onSave).toHaveBeenLastCalledWith(null);
    });
  },
});

// While the expiry is saved, nothing closes the dialog, Cancel and Escape neither: the expiry would
// change all the same.
export const Pending = meta.story({
  args: { expiresAt: in2099, onSave: fn(() => new Promise<void>(() => {})) },
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await waitFor(async () => {
      await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    });
    await expect(within(dialog).queryByRole("button", { name: m.close() })).not.toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await expect(args.onOpenChange).not.toHaveBeenCalled();
  },
});

// Save without a change closes the dialog without saving.
export const Unchanged = meta.story({
  args: { expiresAt: in2099 },
  play: async ({ args, userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await waitFor(async () => {
      await expect(
        screen.queryByRole("dialog", { name: m.signingKeyChangeExpiry() }),
      ).not.toBeInTheDocument();
    });
    await expect(args.onSave).not.toHaveBeenCalled();
  },
});

// The API rejects the day: its message shows on the field, and the dialog stays.
export const Rejected = meta.story({
  args: {
    onSave: fn(async () => {
      throw new InlineEditError(m.signingKeyExpiresOnPast());
    }),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    );
    await typeDay(userEvent, today(getLocalTimeZone()).add({ days: 2 }));
    await userEvent.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await expect(await within(dialog).findByText(m.signingKeyExpiresOnPast())).toBeVisible();
    await expect(
      screen.getByRole("dialog", { name: m.signingKeyChangeExpiry() }),
    ).toBeInTheDocument();
  },
});

// The German texts.
export const German = meta.story({
  args: { expiresAt: in2099 },
  globals: { locale: "de" },
});
