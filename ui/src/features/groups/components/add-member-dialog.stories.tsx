import { http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { getGetCurrentSessionMockHandler } from "@/api/gen/client/sessions/sessions.msw.ts";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { AddMemberDialog } from "@/features/groups/components/add-member-dialog.tsx";
import { addMemberFormSchema } from "@/features/groups/utils/member-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

const groupId = "00000000-0000-4000-8000-000000000101";

// ada, the signed-in identity and a member; grace and linus, who aren't; and ci, whose username is
// its name.
const ada: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};
const grace: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  displayName: "Grace Hopper",
};
const linus: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000004",
  username: "torvalds",
  displayName: "Linus",
};
const ci: IdentityResponse = { id: "00000000-0000-4000-8000-000000000005", username: "ci" };

const members: Array<MemberResponse> = [
  { identityId: ada.id, createdBy: ada.id, createdAt: new Date().toISOString() },
];

// The ids of the identities that the story's handler added.
const added: Array<string> = [];

function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers an add with 204, or with this problem.
function addMember(failure?: { status: number; type?: string }) {
  return http.put("/api/v1/groups/:id/members/:identityId", ({ params }) => {
    if (failure !== undefined) {
      return problem(failure.status, failure.type);
    }
    added.push(String(params.identityId));
    return new HttpResponse(null, { status: 204 });
  });
}

// The dialog, open at first, and a button that opens it again, as the members tab's does.
function OpenDialog(props: Omit<ComponentProps<typeof AddMemberDialog>, "isOpen">) {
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
      <AddMemberDialog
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
  component: AddMemberDialog,
  args: { groupId, canReadMembers: true, isOpen: true, onOpenChange: fn() },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    added.length = 0;
    toastQueue.clear();
    msw.use(
      getGetCurrentSessionMockHandler({
        data: {
          id: "00000000-0000-4000-8000-000000000001",
          identityId: ada.id,
          createdAt: new Date().toISOString(),
          expiresAt: new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString(),
        },
      }),
      getListIdentitiesMockHandler({
        data: [ada, grace, linus, ci],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      http.get("/api/v1/groups/:id/members", () =>
        HttpResponse.json({
          data: members,
          pagination: { offset: 0, limit: 100, nextOffset: null },
        }),
      ),
      addMember(),
    );
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog(title = m.groupMemberAdd()) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function identityInput() {
  return screen.getByRole("combobox", { name: m.groupMemberIdentity() });
}

// The ids of the identities whose options the combobox's list shows, in its order.
async function optionIds() {
  const listbox = await screen.findByRole("listbox");
  return within(listbox)
    .getAllByRole("option")
    .map((option) => option.dataset.key);
}

// Types into the combobox and picks the option of this name.
async function pick(
  userEvent: {
    type: (element: Element, text: string) => Promise<void>;
    click: (element: Element) => Promise<void>;
  },
  search: string,
  name: string,
) {
  await userEvent.type(identityInput(), search);
  await userEvent.click(await screen.findByRole("option", { name: new RegExp(`^${name}`) }));
}

// The user searches an identity by its name and adds it: a toast says so, and the dialog closes.
export const Add = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await expect(identityInput()).toHaveValue(grace.displayName);
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.groupMemberAdded({ name: grace.displayName ?? "" }),
      }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(added).toEqual([grace.id]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// The options are the identities that aren't members yet, by name, each with its avatar and
// @username, where that differs from the name.
export const Options = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(screen.getByRole("button", { name: /Show suggestions/ }));

    await expect(await optionIds()).toEqual([ci.id, grace.id, linus.id]);
    const listbox = screen.getByRole("listbox");
    await expect(within(listbox).getByRole("option", { name: "ci" })).toBeInTheDocument();
    await expect(
      within(listbox).getByRole("option", { name: "Grace Hopper @grace" }),
    ).toBeInTheDocument();
    await expect(within(listbox).queryByRole("option", { name: /Ada Lovelace/ })).toBeNull();
  },
});

// The search matches the username too, with or without the @.
export const SearchByUsername = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(identityInput(), "@torv");

    await expect(await optionIds()).toEqual([linus.id]);

    await userEvent.clear(identityInput());
    await userEvent.type(identityInput(), "valds");
    await waitFor(async () => {
      await expect(await optionIds()).toEqual([linus.id]);
    });
  },
});

// Identities that share a name: the search by username matches only the identity of that username,
// and once one is picked, the menu offers every identity again.
export const SearchSameName = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      getListIdentitiesMockHandler({
        data: [
          ada,
          { id: "00000000-0000-4000-8000-000000000006", username: "alan1", displayName: "Alan" },
          { id: "00000000-0000-4000-8000-000000000007", username: "alan2", displayName: "Alan" },
        ],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(identityInput(), "alan2");

    await expect(await optionIds()).toEqual(["00000000-0000-4000-8000-000000000007"]);

    await userEvent.click(await screen.findByRole("option", { name: "Alan @alan2" }));
    await expect(identityInput()).toHaveValue("Alan");
    await userEvent.click(screen.getByRole("button", { name: /Show suggestions/ }));
    await expect(await optionIds()).toEqual([
      "00000000-0000-4000-8000-000000000006",
      "00000000-0000-4000-8000-000000000007",
    ]);
  },
});

// Without the permission to read the members, the dialog offers every identity: adding a member
// again changes nothing.
export const WithoutReadingMembers = meta.story({
  args: { canReadMembers: false },
  beforeEach: ({ msw }) => {
    msw.use(http.get("/api/v1/groups/:id/members", () => problem(403)));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(screen.getByRole("button", { name: /Show suggestions/ }));

    const listbox = await screen.findByRole("listbox");
    await expect(within(listbox).getAllByRole("option")).toHaveLength(4);
    await expect(
      within(listbox).getByRole("option", { name: "Ada Lovelace @ada" }),
    ).toBeInTheDocument();
  },
});

// The dialog sends nothing without a picked identity.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    const error = addMemberFormSchema.shape.identityId.safeParse(null).error?.issues[0]?.message;
    await expect(await screen.findByText(error ?? "")).toBeVisible();
    await expect(identityInput()).toBeInvalid();
    await expect(added).toEqual([]);
  },
});

// An identity that the API doesn't find shows on the field; the dialog stays, with the pick.
export const IdentityNotFound = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(addMember({ status: 404, type: "https://pkgsilo/problems/identity-not-found" }));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    await waitFor(async () => {
      await expect(identityInput()).toHaveAccessibleDescription(m.groupMemberIdentityNotFound());
    });
    await expect(identityInput()).toHaveValue(grace.displayName);
    await expect(screen.getByRole("dialog", { name: m.groupMemberAdd() })).toBeVisible();
  },
});

// A denied add shows a toast; the dialog stays, with the pick.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(addMember({ status: 403 }));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.groupMemberAddForbidden() }),
    ).toBeVisible();
    await expect(screen.getByRole("dialog", { name: m.groupMemberAdd() })).toBeVisible();
    await expect(identityInput()).toHaveValue(grace.displayName);
  },
});

// Any other failure shows a toast too; the dialog stays, with the pick.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(addMember({ status: 500 }));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    await expect(
      await screen.findByRole("alertdialog", { name: m.groupMemberAddFailed() }),
    ).toBeVisible();
    await expect(identityInput()).toHaveValue(grace.displayName);
  },
});

// Lets go the answer to the add, which the Pending story holds back.
let answer = () => {};

// While the API adds the member, the button shows that it's pending, and nothing closes the dialog:
// neither Escape, a click outside nor Cancel, and there's no close button. Once the API answers,
// the dialog closes.
export const Pending = meta.story({
  beforeEach: ({ msw }) => {
    const held = new Promise<void>((resolve) => {
      answer = resolve;
    });
    // Answers nothing itself, which leaves the request to the meta's handler once it's let go.
    msw.use(
      http.put("/api/v1/groups/:id/members/:identityId", async () => {
        await held;
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await userEvent.click(screen.getByRole("button", { name: m.groupMemberAddSubmit() }));

    await expect(await screen.findByRole("progressbar", { name: m.loading() })).toBeVisible();
    const dialog = screen.getByRole("dialog", { name: m.groupMemberAdd() });
    await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    await expect(within(dialog).queryByRole("button", { name: m.close() })).toBeNull();
    await userEvent.keyboard("{Escape}");
    await userEvent.click(document.body);
    await expect(dialog).toBeVisible();

    answer();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(added).toEqual([grace.id]);
  },
});

// Cancel closes the dialog without adding anything; it opens again with nothing picked.
export const Cancel = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await shownDialog();
    await pick(userEvent, "gra", grace.displayName ?? "");
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
    await expect(added).toEqual([]);

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog();
    await expect(identityInput()).toHaveValue("");
  },
});

// The dialog's texts in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async () => {
    const dialog = await shownDialog(m.groupMemberAdd({}, { locale: "de" }));
    await expect(
      within(dialog).getByRole("combobox", { name: m.groupMemberIdentity({}, { locale: "de" }) }),
    ).toHaveAttribute("placeholder", m.groupMemberIdentitySearch({}, { locale: "de" }));
    await expect(
      within(dialog).getByRole("button", { name: m.groupMemberAddSubmit({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
