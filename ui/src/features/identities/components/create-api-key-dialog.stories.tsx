import { getLocalTimeZone, today } from "@internationalized/date";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, spyOn, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { CreateAPIKeyDialog } from "@/features/identities/components/create-api-key-dialog.tsx";
import { apiKeyNameSchema } from "@/features/identities/utils/api-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateKeyRequest } from "@/api/gen/client/model/createKeyRequest.ts";
import type { CalendarDate } from "@internationalized/date";
import type { ComponentProps } from "react";
import type { MockInstance } from "storybook/test";

const text = { open: "Open", name: "ci-publish" };

const createdKey = "psk_3f9a0c1e7b2d4a68c5e1f0a9b8d7c6e5";

const day = 24 * 60 * 60 * 1000;

// The requests' bodies that the story's handler received.
const requests: Array<CreateKeyRequest> = [];

// Answers a create with the new key, or with this problem.
function createKey(problem?: { status: number; type: string; errors?: Array<object> }) {
  return http.post("/api/v1/identities/:id/api-keys", async ({ request, params }) => {
    const body = (await request.json()) as CreateKeyRequest;
    requests.push(body);
    if (problem !== undefined) {
      return HttpResponse.json(
        { title: "Problem", ...problem },
        { status: problem.status, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    return HttpResponse.json(
      {
        data: {
          id: "00000000-0000-4000-8000-0000000000a1",
          identityId: String(params.id),
          name: body.name,
          keySuffix: createdKey.slice(-4),
          expiresAt: body.expiresAt ?? null,
          lastUsedAt: null,
          createdBy: "00000000-0000-4000-8000-000000000001",
          createdAt: new Date().toISOString(),
          allowedActions: ["apikey:delete"],
          key: createdKey,
        },
      },
      { status: 201 },
    );
  });
}

// The dialog, open at first, and a button that opens it again, as the API keys tab's does.
function OpenDialog(props: Omit<ComponentProps<typeof CreateAPIKeyDialog>, "isOpen">) {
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
      <CreateAPIKeyDialog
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
  component: CreateAPIKeyDialog,
  args: {
    identityId: "00000000-0000-4000-8000-000000000003",
    canSetExpiry: true,
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    requests.length = 0;
    toastQueue.clear();
    msw.use(createKey());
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

// Picks an expiry from the Select.
async function pickExpiry(
  userEvent: { click: (element: Element) => Promise<void> },
  option: string,
) {
  await userEvent.click(screen.getByRole("button", { name: new RegExp(m.apiKeyExpiration()) }));
  await userEvent.click(await screen.findByRole("option", { name: option }));
}

// The user names the key and keeps the expiry of 90 days: the dialog sends both, then shows the key
// with the warning and Done, which closes it.
export const Create = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await expect(
      screen.getByRole("button", { name: new RegExp(m.apiKeyExpiryDays({ days: 90 })) }),
    ).toBeVisible();

    const before = Date.now();
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    const dialog = await shownDialog(m.apiKeyCreatedTitle());
    await expect(within(dialog).getByRole("textbox", { name: m.apiKey() })).toHaveValue(createdKey);
    await expect(within(dialog).getByText(m.apiKeyCopyNow())).toBeVisible();
    await expect(within(dialog).getByRole("button", { name: m.apiKeyCopy() })).toBeVisible();
    await expect(within(dialog).queryByRole("button", { name: m.close() })).toBeNull();

    await expect(requests).toHaveLength(1);
    const [request] = requests;
    await expect(request.name).toBe(text.name);
    const expiresAt = Date.parse(request.expiresAt ?? "");
    await expect(expiresAt).toBeGreaterThanOrEqual(before + 90 * day);
    await expect(expiresAt).toBeLessThanOrEqual(Date.now() + 90 * day);

    await userEvent.click(within(dialog).getByRole("button", { name: m.done() }));
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// While the key shows, neither Escape nor a click outside closes the dialog: only Done does. It
// opens again with an empty form.
export const RevealStaysOpen = meta.story({
  play: async ({ canvas, userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.keyboard("{Enter}");
    const dialog = await shownDialog(m.apiKeyCreatedTitle());

    await userEvent.keyboard("{Escape}");
    await userEvent.click(document.body);
    await expect(dialog).toBeVisible();

    await userEvent.click(within(dialog).getByRole("button", { name: m.done() }));
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog(m.apiKeyCreate());
    await expect(screen.getByLabelText(m.apiKeyName())).toHaveValue("");
  },
});

// The spy on the clipboard of the story's browser, which records what the copy button writes.
let writeText: MockInstance<Clipboard["writeText"]>;

// The copy button copies the key and says so.
export const CopyKey = meta.story({
  beforeEach: () => {
    writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    return () => {
      writeText.mockRestore();
    };
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.keyboard("{Enter}");
    const dialog = await shownDialog(m.apiKeyCreatedTitle());

    await userEvent.click(within(dialog).getByRole("button", { name: m.apiKeyCopy() }));

    await expect(await within(dialog).findByText(m.copied())).toBeInTheDocument();
    await expect(writeText).toHaveBeenCalledWith(createdKey);
  },
});

// A key that never expires is sent with no expiry.
export const Never = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await pickExpiry(userEvent, m.apiKeyExpiryNever());
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await shownDialog(m.apiKeyCreatedTitle());
    await expect(requests).toEqual([{ name: text.name, expiresAt: null }]);
  },
});

// Types a day into the date picker's segments, from its first one, the month in English.
async function typeDay(
  userEvent: {
    click: (element: Element) => Promise<void>;
    keyboard: (text: string) => Promise<void>;
  },
  first: Element,
  date: CalendarDate,
) {
  await userEvent.click(first);
  const pad = (value: number) => String(value).padStart(2, "0");
  await userEvent.keyboard(`${pad(date.month)}${pad(date.day)}${date.year}`);
}

// "Custom date…" shows the date picker, which needs a day after today before the dialog creates the
// key; the key expires at the start of the picked day.
export const CustomDate = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await expect(screen.queryByRole("group", { name: m.apiKeyExpiresOn() })).toBeNull();
    await pickExpiry(userEvent, m.apiKeyExpiryCustom());

    // Without a day, the dialog can't create the key.
    const submit = screen.getByRole("button", { name: m.apiKeyCreateSubmit() });
    await expect(submit).toBeDisabled();

    // Today is too early, which shows once the user leaves the field; tomorrow, typed into the
    // segments (month, day, year in English), will do.
    const picker = screen.getByRole("group", { name: m.apiKeyExpiresOn() });
    const [month] = within(picker).getAllByRole("spinbutton");
    const now = today(getLocalTimeZone());
    await typeDay(userEvent, month, now);
    await userEvent.click(screen.getByLabelText(m.apiKeyName()));
    await expect(await screen.findByText(m.apiKeyExpiresOnPast())).toBeVisible();
    await expect(submit).toBeDisabled();
    await typeDay(userEvent, month, now.add({ days: 1 }));
    await waitFor(async () => {
      await expect(screen.queryByText(m.apiKeyExpiresOnPast())).toBeNull();
    });

    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));
    await shownDialog(m.apiKeyCreatedTitle());
    const expiresAt = new Date(requests[0]?.expiresAt ?? "");
    await expect(expiresAt.getTime()).toBeGreaterThan(Date.now());
    await expect(expiresAt.getHours()).toBe(0);
    await expect(expiresAt.getMinutes()).toBe(0);
  },
});

// Without the permission to set the expiry, the field hides and the request has none: the key never
// expires.
export const WithoutExpiry = meta.story({
  args: { canSetExpiry: false },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await expect(screen.queryByText(m.apiKeyExpiration())).toBeNull();

    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await shownDialog(m.apiKeyCreatedTitle());
    await expect(requests).toEqual([{ name: text.name }]);
  },
});

// The dialog sends nothing without a name.
export const Invalid = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), " ");
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    const error = apiKeyNameSchema.safeParse(" ").error?.issues[0]?.message ?? "";
    await expect(await screen.findByText(error)).toBeVisible();
    await expect(screen.getByLabelText(m.apiKeyName())).toBeInvalid();
    await expect(requests).toEqual([]);
  },
});

// A name that the API rejects shows on its field; the dialog stays, with the input.
export const NameRejected = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      createKey({
        status: 422,
        type: "https://pkgsilo/problems/invalid-body",
        errors: [{ pointer: "#/name", detail: "is invalid" }],
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    const name = screen.getByLabelText(m.apiKeyName());
    await userEvent.type(name, text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await waitFor(async () => {
      await expect(name).toHaveAccessibleDescription(m.apiKeyNameInvalid());
    });
    await expect(name).toHaveValue(text.name);
    await expect(screen.getByRole("dialog", { name: m.apiKeyCreate() })).toBeVisible();
  },
});

// An expiry that the API rejects, as one that has passed meanwhile, shows on the expiry.
export const ExpiryRejected = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      createKey({
        status: 422,
        type: "https://pkgsilo/problems/invalid-body",
        errors: [{ pointer: "#/expiresAt", detail: "must be in the future" }],
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await expect(await screen.findByText(m.apiKeyExpiresOnPast())).toBeVisible();
  },
});

// A denied create shows a toast; the dialog stays, with the input.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(createKey({ status: 403, type: "about:blank" }));
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.apiKeyCreateForbidden() }),
    ).toBeVisible();
    await expect(screen.getByRole("dialog", { name: m.apiKeyCreate() })).toBeVisible();
    await expect(screen.getByLabelText(m.apiKeyName())).toHaveValue(text.name);
  },
});

// Any other failure shows a toast too; the dialog stays.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(createKey({ status: 500, type: "about:blank" }));
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.apiKeyCreateFailed() }),
    ).toBeVisible();
    await expect(screen.getByLabelText(m.apiKeyName())).toHaveValue(text.name);
  },
});

// Lets go the answer to the create, which the Pending story holds back.
let answer = () => {};

// While the API creates the key, the button shows that it's pending, and nothing closes the dialog,
// since the key would then come once it has gone: neither Escape, a click outside nor Cancel, and
// there's no close button. Once the API answers, the key shows.
export const Pending = meta.story({
  beforeEach: ({ msw }) => {
    const held = new Promise<void>((resolve) => {
      answer = resolve;
    });
    // Answers nothing itself, which leaves the request to the meta's handler once it's let go.
    msw.use(
      http.post("/api/v1/identities/:id/api-keys", async () => {
        await held;
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.apiKeyCreateSubmit() }));

    await expect(await screen.findByRole("progressbar", { name: m.loading() })).toBeVisible();
    const dialog = screen.getByRole("dialog", { name: m.apiKeyCreate() });
    await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    await expect(within(dialog).queryByRole("button", { name: m.close() })).toBeNull();
    await userEvent.keyboard("{Escape}");
    await userEvent.click(document.body);
    await expect(dialog).toBeVisible();

    answer();
    const revealed = await shownDialog(m.apiKeyCreatedTitle());
    await expect(within(revealed).getByRole("textbox", { name: m.apiKey() })).toHaveValue(
      createdKey,
    );
  },
});

// Cancel closes the dialog without creating anything.
export const Cancel = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog(m.apiKeyCreate());
    await userEvent.type(screen.getByLabelText(m.apiKeyName()), text.name);
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
    await expect(requests).toEqual([]);
  },
});

// The dialog's texts in German, the key's step too.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ userEvent }) => {
    await shownDialog(m.apiKeyCreate({}, { locale: "de" }));
    await expect(
      screen.getByRole("button", {
        name: new RegExp(m.apiKeyExpiryDays({ days: 90 }, { locale: "de" })),
      }),
    ).toBeVisible();

    await userEvent.type(screen.getByLabelText(m.apiKeyName({}, { locale: "de" })), text.name);
    await userEvent.keyboard("{Enter}");

    const dialog = await shownDialog(m.apiKeyCreatedTitle({}, { locale: "de" }));
    await expect(within(dialog).getByText(m.apiKeyCopyNow({}, { locale: "de" }))).toBeVisible();
    await expect(
      within(dialog).getByRole("button", { name: m.done({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
