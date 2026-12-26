import { http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { CreateDistributionDialog } from "@/features/repositories/components/create-distribution-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const text = { open: "Open" };

const repositoryId = "00000000-0000-4000-8000-000000000401";

// The distributions that the story's handler created.
const created: Array<{ name: string; maxVersions?: number }> = [];

function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers a create with 201, or with this problem.
function createDistribution(failure?: { status: number; type?: string }) {
  return http.post("/api/v1/repositories/:id/distributions", async ({ request }) => {
    if (failure !== undefined) {
      return problem(failure.status, failure.type);
    }
    const body = (await request.json()) as { name: string; maxVersions?: number };
    created.push(body);
    return HttpResponse.json(
      {
        data: {
          ...body,
          createdBy: "00000000-0000-4000-8000-000000000002",
          createdAt: new Date().toISOString(),
        },
      },
      { status: 201 },
    );
  });
}

// The dialog, open at first, and a button that opens it again, as the distributions tab's does.
function OpenDialog(props: Omit<ComponentProps<typeof CreateDistributionDialog>, "isOpen">) {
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
      <CreateDistributionDialog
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
  component: CreateDistributionDialog,
  args: { repositoryId, canLimitVersions: true, isOpen: true, onOpenChange: fn() },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    created.length = 0;
    toastQueue.clear();
    msw.use(
      createDistribution(),
      http.get("/api/v1/repositories/:id/distributions", () =>
        HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
      ),
    );
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog(title = m.repositoryDistributionNew()) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function nameInput() {
  return screen.getByRole("textbox", { name: m.repositoryDistributionName() });
}

function maxVersionsInput() {
  return screen.getByRole("textbox", { name: m.repositoryDistributionMaxVersions() });
}

function submitButton() {
  return screen.getByRole("button", { name: m.repositoryDistributionCreate() });
}

// The user names the distribution and creates it, which keeps all versions unless they change it: a
// toast says so, and the dialog closes.
export const Create = meta.story({
  play: async ({ args, userEvent }) => {
    await shownDialog();
    await expect(nameInput()).toHaveAccessibleDescription(m.repositoryDistributionNameHint());
    await expect(maxVersionsInput()).toHaveValue("0");
    await expect(maxVersionsInput()).toHaveAccessibleDescription(
      m.repositoryDistributionMaxVersionsHint(),
    );
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.repositoryDistributionCreated({ name: "bookworm" }),
      }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(created).toEqual([{ name: "bookworm", maxVersions: 0 }]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// The distribution keeps as many versions as the user enters.
export const WithLimit = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.clear(maxVersionsInput());
    await userEvent.type(maxVersionsInput(), "3");
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(created).toEqual([{ name: "bookworm", maxVersions: 3 }]);
    });
  },
});

// An actor that may create distributions, but not update them, may not set a limit: the dialog has no
// field for it, and the distribution keeps all versions.
export const WithoutLimitPermission = meta.story({
  args: { canLimitVersions: false },
  play: async ({ userEvent }) => {
    await shownDialog();
    await expect(
      screen.queryByRole("textbox", { name: m.repositoryDistributionMaxVersions() }),
    ).toBeNull();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(created).toEqual([{ name: "bookworm", maxVersions: 0 }]);
    });
  },
});

// An emptied limit counts as 0, which keeps all versions.
export const EmptiedLimit = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.clear(maxVersionsInput());
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(created).toEqual([{ name: "bookworm", maxVersions: 0 }]);
    });
  },
});

// The dialog sends nothing without a name.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(nameInput()).toHaveAccessibleDescription(
        expect.stringContaining(m.repositoryDistributionNameRequired()),
      );
    });
    await expect(nameInput()).toBeInvalid();
    await expect(created).toEqual([]);
  },
});

// The dialog sends nothing with a name that breaks the rules.
export const Invalid = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "Bookworm");
    await userEvent.click(submitButton());

    await expect(await screen.findByText(m.repositoryDistributionNameInvalid())).toBeVisible();
    await expect(created).toEqual([]);
  },
});

// A name that the repository has already shows on the field; the dialog stays, with the name.
export const NameTaken = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      createDistribution({
        status: 409,
        type: "https://pkgsilo/problems/distribution-name-taken",
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(nameInput()).toHaveAccessibleDescription(
        expect.stringContaining(m.repositoryDistributionNameTaken()),
      );
    });
    await expect(nameInput()).toHaveValue("bookworm");
  },
});

// A denied create shows a toast; the dialog stays, with the name.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(createDistribution({ status: 403 }));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.repositoryDistributionCreateForbidden() }),
    ).toBeVisible();
    await expect(screen.getByRole("dialog", { name: m.repositoryDistributionNew() })).toBeVisible();
    await expect(nameInput()).toHaveValue("bookworm");
  },
});

// Any other failure shows a toast too; the dialog stays, with the name.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(createDistribution({ status: 500 }));
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.repositoryDistributionCreateFailed() }),
    ).toBeVisible();
    await expect(nameInput()).toHaveValue("bookworm");
  },
});

// Lets go the answer to the create, which the Pending story holds back.
let answer = () => {};

// While the API creates the distribution, the button shows that it's pending, and nothing closes
// the dialog: neither Escape, a click outside nor Cancel, and there's no close button. Once the API
// answers, the dialog closes.
export const Pending = meta.story({
  beforeEach: ({ msw }) => {
    const held = new Promise<void>((resolve) => {
      answer = resolve;
    });
    // Answers nothing itself, which leaves the request to the meta's handler once it's let go.
    msw.use(
      http.post("/api/v1/repositories/:id/distributions", async () => {
        await held;
      }),
    );
  },
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(submitButton());

    await expect(await screen.findByRole("progressbar", { name: m.loading() })).toBeVisible();
    const dialog = screen.getByRole("dialog", { name: m.repositoryDistributionNew() });
    await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    await expect(within(dialog).queryByRole("button", { name: m.close() })).toBeNull();
    await userEvent.keyboard("{Escape}");
    await userEvent.click(document.body);
    await expect(dialog).toBeVisible();

    answer();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(created).toEqual([{ name: "bookworm", maxVersions: 0 }]);
  },
});

// Cancel closes the dialog without creating anything; it opens again empty.
export const Cancel = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await shownDialog();
    await userEvent.type(nameInput(), "bookworm");
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
    await expect(created).toEqual([]);

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog();
    await expect(nameInput()).toHaveValue("");
  },
});

// The dialog's texts in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async () => {
    const dialog = await shownDialog(m.repositoryDistributionNew({}, { locale: "de" }));
    await expect(
      within(dialog).getByRole("textbox", {
        name: m.repositoryDistributionName({}, { locale: "de" }),
      }),
    ).toHaveAccessibleDescription(m.repositoryDistributionNameHint({}, { locale: "de" }));
    await expect(
      within(dialog).getByRole("button", {
        name: m.repositoryDistributionCreate({}, { locale: "de" }),
      }),
    ).toBeVisible();
  },
});
