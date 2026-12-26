import { http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { ChangeMaxVersionsDialog } from "@/features/repositories/components/change-max-versions-dialog.tsx";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

const text = { open: "Open" };

// The bodies of the patches that the story's handler took.
const patches: Array<unknown> = [];

// Answers a patch with the changed distribution, or with a problem of this status.
function patchDistribution(failure?: number) {
  return http.patch("/api/v1/repositories/:id/distributions/:name", async ({ params, request }) => {
    if (failure !== undefined) {
      return HttpResponse.json(
        { type: "about:blank", title: "Problem", status: failure },
        { status: failure, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    const body = (await request.json()) as { maxVersions: number };
    patches.push(body);
    return HttpResponse.json({ data: { name: params.name, ...body } });
  });
}

// The dialog, open at first, and a button that opens it again, as the distribution's page does.
function OpenDialog(props: Omit<ComponentProps<typeof ChangeMaxVersionsDialog>, "isOpen">) {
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
      <ChangeMaxVersionsDialog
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
  component: ChangeMaxVersionsDialog,
  args: {
    repositoryId: "00000000-0000-4000-8000-000000000401",
    name: "bookworm",
    maxVersions: 5,
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    patches.length = 0;
    toastQueue.clear();
    msw.use(patchDistribution());
  },
});

// The dialog, once it has faded in.
async function shownDialog() {
  const dialog = await screen.findByRole("dialog", {
    name: m.repositoryDistributionChangeMaxVersions(),
  });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function input() {
  return screen.getByRole("textbox", { name: m.repositoryDistributionMaxVersions() });
}

function submitButton() {
  return screen.getByRole("button", { name: m.repositoryDistributionChangeMaxVersionsSubmit() });
}

async function expectClosed() {
  await waitFor(async () => {
    await expect(screen.queryByRole("dialog")).toBeNull();
  });
}

// The dialog starts with the current limit, and says what it leads to. A new one is saved: a toast
// says so, and the dialog closes.
export const Change = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await expect(input()).toHaveValue("5");
    await expect(input()).toHaveAccessibleDescription(m.repositoryDistributionMaxVersionsHint());
    await userEvent.clear(input());
    await userEvent.type(input(), "3");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.repositoryDistributionMaxVersionsChanged({ name: "bookworm", count: 3 }),
      }),
    ).toBeVisible();
    await expectClosed();
    await expect(patches).toEqual([{ maxVersions: 3 }]);
  },
});

// An emptied field counts as 0, which turns the limit off.
export const Emptied = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.clear(input());
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", {
        name: m.repositoryDistributionMaxVersionsRemoved({ name: "bookworm" }),
      }),
    ).toBeVisible();
    await expect(patches).toEqual([{ maxVersions: 0 }]);
  },
});

// An unchanged limit closes the dialog without a request.
export const Unchanged = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.click(submitButton());

    await expectClosed();
    await expect(patches).toEqual([]);
  },
});

// The field takes neither a minus nor a decimal separator, so only whole numbers are saved.
export const WholeNumbersOnly = meta.story({
  play: async ({ userEvent }) => {
    await shownDialog();
    await userEvent.clear(input());
    await userEvent.type(input(), "-2.5");
    await expect(input()).toHaveValue("25");
    await userEvent.keyboard("{Enter}");

    await waitFor(async () => {
      await expect(patches).toEqual([{ maxVersions: 25 }]);
    });
  },
});

// A denied change shows a toast; the dialog stays, with the number.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(patchDistribution(403));
  },
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.clear(input());
    await userEvent.type(input(), "3");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.repositorySaveForbidden() }),
    ).toBeVisible();
    await expect(dialog).toBeVisible();
    await expect(input()).toHaveValue("3");
  },
});

// Any other failure shows a toast too; the dialog stays, with the number.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(patchDistribution(500));
  },
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.clear(input());
    await userEvent.type(input(), "3");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.repositorySaveFailed() }),
    ).toBeVisible();
    await expect(dialog).toBeVisible();
    await expect(input()).toHaveValue("3");
  },
});

// Lets go the answer to the patch, which the Pending story holds back.
let answer = () => {};

// While the API saves the limit, nothing closes the dialog: neither Escape nor Cancel, and there's
// no close button. Once the API answers, the dialog closes.
export const Pending = meta.story({
  beforeEach: ({ msw }) => {
    const held = new Promise<void>((resolve) => {
      answer = resolve;
    });
    // Answers nothing itself, which leaves the request to the meta's handler once it's let go.
    msw.use(
      http.patch("/api/v1/repositories/:id/distributions/:name", async () => {
        await held;
      }),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.clear(input());
    await userEvent.type(input(), "3");
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(within(dialog).getByRole("button", { name: m.cancel() })).toBeDisabled();
    });
    await expect(within(dialog).queryByRole("button", { name: m.close() })).toBeNull();
    await userEvent.keyboard("{Escape}");
    await expect(dialog).toBeVisible();

    answer();
    await expectClosed();
  },
});

// Cancel closes the dialog without a change; it opens again with the current limit.
export const Cancel = meta.story({
  play: async ({ canvas, userEvent }) => {
    await shownDialog();
    await userEvent.clear(input());
    await userEvent.type(input(), "3");
    await userEvent.click(screen.getByRole("button", { name: m.cancel() }));
    await expectClosed();
    await expect(patches).toEqual([]);

    await userEvent.click(canvas.getByRole("button", { name: text.open }));
    await shownDialog();
    await expect(input()).toHaveValue("5");
  },
});

// The dialog's texts in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async () => {
    const dialog = await screen.findByRole("dialog", {
      name: m.repositoryDistributionChangeMaxVersions({}, { locale: "de" }),
    });
    await expect(
      within(dialog).getByRole("textbox", {
        name: m.repositoryDistributionMaxVersions({}, { locale: "de" }),
      }),
    ).toHaveAccessibleDescription(m.repositoryDistributionMaxVersionsHint({}, { locale: "de" }));
  },
});
