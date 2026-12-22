import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { PasswordDialog } from "@/features/identities/components/password-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { SetPasswordRequest } from "@/api/gen/client/model/setPasswordRequest.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

// The requests' bodies that the story's handler received.
const requests: Array<SetPasswordRequest> = [];

// Answers a set with the new password, or with this problem.
function setPassword(problem?: { status: number; type: string; errors?: Array<object> }) {
  return http.put("/api/v1/identities/:id/password", async ({ request }) => {
    requests.push((await request.json()) as SetPasswordRequest);
    if (problem !== undefined) {
      return HttpResponse.json(
        { title: "Problem", ...problem },
        { status: problem.status, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    return HttpResponse.json({
      data: { setAt: new Date().toISOString(), allowedActions: ["password:change"] },
    });
  });
}

const wrongCurrentPassword = {
  status: 422,
  type: "https://pkgsilo/problems/invalid-body",
  errors: [{ pointer: "#/currentPassword", detail: "does not match the current password" }],
};

// The API's answer to a reset by an actor that may only change the password.
const currentPasswordRequired = {
  status: 422,
  type: "https://pkgsilo/problems/invalid-body",
  errors: [{ pointer: "#/currentPassword", detail: "is required to change the password" }],
};

// The dialog, open at first, and a button that opens it again, as the identity page's menu does.
function OpenDialog(props: Omit<ComponentProps<typeof PasswordDialog>, "isOpen">) {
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
      <PasswordDialog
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

const meta = preview.meta({
  component: PasswordDialog,
  args: {
    identityId: "00000000-0000-4000-8000-000000000003",
    name: "Grace Hopper",
    mode: "change",
    isSelf: true,
    isOpen: true,
    onOpenChange: fn(),
    onSet: fn(),
  } as const,
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    requests.length = 0;
    toastQueue.clear();
    msw.use(setPassword());
  },
});

// The dialog with this title, once it has entered: it fades in.
async function shownDialog(title: string) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

// Fills the dialog's fields: the current password where it asks for it, the new one and its
// confirmation.
async function fill(
  userEvent: { type: (element: Element, text: string) => Promise<void> },
  values: { current?: string; next: string; confirm?: string },
) {
  if (values.current !== undefined) {
    await userEvent.type(screen.getByLabelText(m.passwordCurrent()), values.current);
  }
  await userEvent.type(screen.getByLabelText(m.passwordNew()), values.next);
  await userEvent.type(screen.getByLabelText(m.passwordConfirm()), values.confirm ?? values.next);
}

// The user changes its own password with the current one: the dialog sends both, closes and
// reports it.
export const Change = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await shownDialog(m.passwordChangeTitle());
    await expect(screen.queryByText(m.passwordResetSignsOut({ name: args.name }))).toBeNull();

    await fill(userEvent, { current: "old secret", next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordChange() }));

    await waitFor(async () => {
      await expect(args.onSet).toHaveBeenCalledOnce();
    });
    await waitFor(async () => {
      await expect(dialog).not.toBeInTheDocument();
    });
    await expect(requests).toEqual([{ newPassword: "new secret", currentPassword: "old secret" }]);
  },
});

// A reset of another identity's password asks for no current one and warns that it signs that
// identity out everywhere.
export const ResetOther = meta.story({
  args: { mode: "reset", isSelf: false },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordResetTitle());
    await expect(screen.getByText(m.passwordResetSignsOut({ name: args.name }))).toBeVisible();
    await expect(screen.queryByLabelText(m.passwordCurrent())).toBeNull();

    await fill(userEvent, { next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordReset() }));

    await waitFor(async () => {
      await expect(args.onSet).toHaveBeenCalledOnce();
    });
    await expect(requests).toEqual([{ newPassword: "new secret" }]);
  },
});

// A reset of one's own password asks for no current one, without the warning about another
// identity.
export const ResetSelf = meta.story({
  args: { mode: "reset", isSelf: true },
  play: async ({ args }) => {
    await shownDialog(m.passwordResetTitle());
    await expect(screen.queryByText(m.passwordResetSignsOut({ name: args.name }))).toBeNull();
    await expect(screen.queryByLabelText(m.passwordCurrent())).toBeNull();
    await expect(screen.getByLabelText(m.passwordNew())).toBeVisible();
  },
});

// Each field shows its password with its toggle.
export const ShowPassword = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    const next = screen.getByLabelText(m.passwordNew());
    await userEvent.type(next, "new secret");

    // The toggles of the current password, the new one and its confirmation.
    const [, toggle] = screen.getAllByRole("button", { name: m.passwordShow() }) as [
      HTMLElement,
      HTMLElement,
      HTMLElement,
    ];
    await userEvent.click(toggle);

    await expect(next).toHaveAttribute("type", "text");
    await expect(screen.getByLabelText(m.passwordCurrent())).toHaveAttribute("type", "password");
  },
});

// The dialog checks only that the fields aren't empty and that both new ones match, and sends
// nothing until they do.
export const Invalid = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    await userEvent.click(screen.getByRole("button", { name: m.passwordChange() }));

    await expect(await screen.findByText(m.passwordCurrentRequired())).toBeVisible();
    await expect(screen.getByText(m.passwordNewRequired())).toBeVisible();

    await fill(userEvent, { current: "old secret", next: "new secret", confirm: "new secrte" });

    await expect(await screen.findByText(m.passwordMismatch())).toBeVisible();
    await expect(screen.getByLabelText(m.passwordConfirm())).toBeInvalid();
    await expect(requests).toEqual([]);
    await expect(args.onSet).not.toHaveBeenCalled();
  },
});

// A wrong current password shows on its field; the dialog stays, with the input.
export const WrongCurrentPassword = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(setPassword(wrongCurrentPassword));
  },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    await fill(userEvent, { current: "wrong", next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordChange() }));

    const current = screen.getByLabelText(m.passwordCurrent());
    await waitFor(async () => {
      await expect(current).toHaveAccessibleDescription(m.passwordWrongCurrent());
    });
    await expect(current).toHaveValue("wrong");
    await expect(screen.getByLabelText(m.passwordNew())).toHaveValue("new secret");
    await expect(args.onSet).not.toHaveBeenCalled();
  },
});

// A reset that the API answers as a change without the current password, since the actor may only
// change it, shows a toast; the dialog stays, with the input.
export const ResetNeedsCurrentPassword = meta.story({
  args: { mode: "reset", isSelf: false },
  beforeEach: ({ msw }) => {
    msw.use(setPassword(currentPasswordRequired));
  },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordResetTitle());
    await fill(userEvent, { next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordReset() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.passwordResetForbidden() }),
    ).toBeVisible();
    await expect(screen.getByRole("dialog", { name: m.passwordResetTitle() })).toBeVisible();
    await expect(screen.getByLabelText(m.passwordNew())).toHaveValue("new secret");
    await expect(args.onSet).not.toHaveBeenCalled();
  },
});

// A denied set shows a toast; the dialog stays, with the input.
export const Forbidden = meta.story({
  args: { mode: "reset", isSelf: false },
  beforeEach: ({ msw }) => {
    msw.use(setPassword({ status: 403, type: "about:blank" }));
  },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordResetTitle());
    await fill(userEvent, { next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordReset() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.passwordSetForbidden() }),
    ).toBeVisible();
    await expect(screen.getByRole("dialog", { name: m.passwordResetTitle() })).toBeVisible();
    await expect(screen.getByLabelText(m.passwordNew())).toHaveValue("new secret");
    await expect(args.onSet).not.toHaveBeenCalled();
  },
});

// Any other failure shows a toast too; the dialog stays.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(setPassword({ status: 500, type: "about:blank" }));
  },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    await fill(userEvent, { current: "old secret", next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordChange() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.passwordSetFailed() }),
    ).toBeVisible();
    await expect(screen.getByLabelText(m.passwordCurrent())).toHaveValue("old secret");
    await expect(args.onSet).not.toHaveBeenCalled();
  },
});

// While the API sets the password, the button shows that it's pending, and nothing closes the dialog,
// Cancel and Escape neither: the password would change all the same.
export const Pending = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(http.put("/api/v1/identities/:id/password", () => delay("infinite")));
  },
  play: async ({ args, userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    await fill(userEvent, { current: "old secret", next: "new secret" });
    await userEvent.click(screen.getByRole("button", { name: m.passwordChange() }));

    await expect(await screen.findByRole("progressbar", { name: m.loading() })).toBeVisible();
    await expect(screen.getByRole("button", { name: m.cancel() })).toBeDisabled();
    await expect(screen.queryByRole("button", { name: m.close() })).not.toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await expect(args.onOpenChange).not.toHaveBeenCalled();
    await expect(screen.getByRole("dialog", { name: m.passwordChangeTitle() })).toBeVisible();
  },
});

// Cancel closes the dialog without setting anything, and it opens empty again.
export const Cancel = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await shownDialog(m.passwordChangeTitle());
    await userEvent.type(screen.getByLabelText(m.passwordCurrent()), "old secret");
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await expect(await screen.findByLabelText(m.passwordCurrent())).toHaveValue("");
    await expect(requests).toEqual([]);
  },
});

// The dialog's texts in German.
export const German = meta.story({
  args: { mode: "reset", isSelf: false },
  globals: { locale: "de" },
  play: async ({ args }) => {
    await shownDialog(m.passwordResetTitle({}, { locale: "de" }));
    await expect(
      screen.getByText(m.passwordResetSignsOut({ name: args.name }, { locale: "de" })),
    ).toBeVisible();
    await expect(
      screen.getByLabelText(m.passwordConfirm({}, { locale: "de" })),
    ).toBeInTheDocument();
  },
});
