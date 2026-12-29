import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { GenerateSigningKeyDialog } from "@/features/signing-keys/components/generate-signing-key-dialog.tsx";
import { m } from "@/paraglide/messages.js";
import { codeEditorText, codeEditorVisibleLines } from "@/test/code-editor.ts";

import type { GenerateSigningKeyRequest } from "@/api/gen/client/model/generateSigningKeyRequest.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

// The generations that the story's handler received.
const received: Array<GenerateSigningKeyRequest> = [];

function problem(status: number, type = "about:blank") {
  return HttpResponse.json(
    { type, title: "Problem", status },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers each generation with the next of these problems, then with the generated key, and
// records it.
function generateSigningKey(...problems: Array<() => Response>) {
  return http.post("/api/v1/signing-keys", async ({ request }) => {
    const body = (await request.json()) as GenerateSigningKeyRequest;
    received.push(body);
    const answer = problems.at(received.length - 1);
    if (answer !== undefined) {
      return answer();
    }
    return HttpResponse.json(
      { data: { id: "00000000-0000-4000-8000-000000000699", name: body.name } },
      { status: 201 },
    );
  });
}

// The dialog, open at first, and a button that opens it again, as the list page's does.
function OpenDialog(props: Omit<ComponentProps<typeof GenerateSigningKeyDialog>, "isOpen">) {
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
      <GenerateSigningKeyDialog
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
  component: GenerateSigningKeyDialog,
  args: {
    DescriptionEditor: MarkdownEditor,
    canCreateExpiry: true,
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    received.length = 0;
    toastQueue.clear();
    msw.use(generateSigningKey());
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog() {
  const dialog = await screen.findByRole("dialog", { name: m.signingKeyGenerate() });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function submitButton() {
  return screen.getByRole("button", { name: m.signingKeyGenerateSubmit() });
}

function descriptionEditor(dialog: HTMLElement) {
  return within(dialog).getByRole("textbox", { name: m.signingKeyDescription() });
}

type User = {
  type: (element: HTMLElement, text: string) => Promise<void>;
  click: (element: HTMLElement) => Promise<void>;
};

// Fills in the name and the user name, and generates.
async function generateWith(userEvent: User, name = "releases") {
  const dialog = await shownDialog();
  await userEvent.type(within(dialog).getByLabelText(m.signingKeyName()), name);
  await userEvent.type(within(dialog).getByLabelText(m.signingKeyUserName()), "Example Releases");
  await userEvent.click(submitButton());
  return dialog;
}

// The user names the key and its user ID, and generates it: a toast says so, and the dialog
// closes.
export const Generate = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await shownDialog();
    await expect(descriptionEditor(dialog)).toHaveAccessibleDescription(m.markdownEditorHint());
    await expect(
      within(dialog).getByRole("group", { name: m.signingKeyExpiresOn() }),
    ).toBeVisible();
    await userEvent.type(
      within(dialog).getByLabelText(m.signingKeyUserEmail()),
      "releases@example.org",
    );

    await generateWith(userEvent);

    await expect(
      await screen.findByRole("alertdialog", { name: m.signingKeyGenerated({ name: "releases" }) }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received).toEqual([
      { name: "releases", userName: "Example Releases", userEmail: "releases@example.org" },
    ]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// Tab goes from the name through the description to the user name, and back. Enter in the description
// starts a new line, which continues a list, and generates nothing.
export const WritingADescription = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    const editor = descriptionEditor(dialog);
    await userEvent.click(within(dialog).getByLabelText(m.signingKeyName()));
    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await userEvent.keyboard("**Signs**:{Enter}{Enter}- stable{Enter}nightly");
    await expect(codeEditorText(editor)).toBe("**Signs**:\n\n- stable\n- nightly");
    await expect(received).toEqual([]);

    await userEvent.tab();
    await expect(within(dialog).getByLabelText(m.signingKeyUserName())).toHaveFocus();
    await userEvent.tab({ shift: true });
    await expect(editor).toHaveFocus();

    await generateWith(userEvent);
    await waitFor(async () => {
      await expect(received).toEqual([
        {
          name: "releases",
          description: "**Signs**:\n\n- stable\n- nightly",
          userName: "Example Releases",
        },
      ]);
    });
  },
});

// The description's editor has at least 2 lines and grows to 8, then it scrolls.
export const LongDescription = meta.story({
  play: async ({ userEvent }) => {
    const editor = descriptionEditor(await shownDialog());
    await waitFor(() => expect(codeEditorVisibleLines(editor)).toBe(2));

    await userEvent.click(editor);
    await userEvent.paste(
      Array.from({ length: 30 }, (_, index) => `- Item ${index + 1}`).join("\n"),
    );
    await waitFor(() => expect(codeEditorVisibleLines(editor)).toBe(8));
  },
});

// Escape in the description closes the dialog, as in the other fields, even while text is selected.
export const EscapeInDescription = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.click(descriptionEditor(dialog));
    await userEvent.keyboard("Draft{Control>}a{/Control}{Escape}");

    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// The dialog sends nothing without a name and a user name.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(within(dialog).getByLabelText(m.signingKeyName())).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyNameRequired()),
      );
    });
    await expect(within(dialog).getByLabelText(m.signingKeyUserName())).toHaveAccessibleDescription(
      expect.stringContaining(m.signingKeyUserNameRequired()),
    );
    await expect(received).toEqual([]);
  },
});

// While the key generates, which takes seconds, the button shows a spinner, a notice says to wait,
// and nothing closes the dialog, Escape in the description neither, which keeps its text and can still
// be changed, as the other fields.
export const Generating = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.post("/api/v1/signing-keys", async () => {
        await delay("infinite");
        return new HttpResponse(null, { status: 500 });
      }),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await generateWith(userEvent);

    await waitFor(async () => {
      await expect(submitButton()).toHaveAttribute("data-pending");
    });
    await expect(within(dialog).getByRole("status")).toHaveTextContent(m.signingKeyGenerating());
    await expect(screen.getByRole("button", { name: m.cancel() })).toBeDisabled();
    const editor = descriptionEditor(dialog);
    await userEvent.click(editor);
    await userEvent.keyboard("Late{Escape}");
    await expect(codeEditorText(editor)).toBe("Late");
    await expect(screen.getByRole("dialog", { name: m.signingKeyGenerate() })).toBeVisible();
  },
});

// A taken name shows on the name, and a member that the API rejects on its field.
export const Rejected = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      generateSigningKey(
        () => problem(409, "https://pkgsilo/problems/signing-key-name-taken"),
        () =>
          HttpResponse.json(
            {
              type: "https://pkgsilo/problems/invalid-body",
              title: "Invalid body",
              status: 422,
              errors: [{ pointer: "#/userName", detail: "cannot form an OpenPGP user ID" }],
            },
            { status: 422, headers: { "Content-Type": "application/problem+json" } },
          ),
      ),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await generateWith(userEvent);
    const name = within(dialog).getByLabelText(m.signingKeyName());

    await waitFor(async () => {
      await expect(name).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyNameTaken()),
      );
    });

    await userEvent.type(name, "2");
    await userEvent.click(submitButton());
    await waitFor(async () => {
      await expect(
        within(dialog).getByLabelText(m.signingKeyUserName()),
      ).toHaveAccessibleDescription(expect.stringContaining(m.signingKeyUserNameInvalid()));
    });
    await expect(received).toHaveLength(2);
  },
});

// A denied generation shows above the fields, which keep the input.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(generateSigningKey(() => problem(403)));
  },
  play: async ({ userEvent }) => {
    const dialog = await generateWith(userEvent);

    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.signingKeyGenerateForbidden(),
    );
    await expect(within(dialog).getByLabelText(m.signingKeyName())).toHaveValue("releases");
  },
});

// Without the creates of the description and the expiry, their inputs hide.
export const WithoutOptionalFields = meta.story({
  args: { DescriptionEditor: undefined, canCreateExpiry: false },
  play: async () => {
    const dialog = await shownDialog();
    await expect(within(dialog).queryByLabelText(m.signingKeyDescription())).toBeNull();
    await expect(within(dialog).queryByRole("group", { name: m.signingKeyExpiresOn() })).toBeNull();
  },
});

// In German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async () => {
    await expect(
      await screen.findByRole("dialog", {
        name: m.signingKeyGenerate({}, { locale: "de" }),
      }),
    ).toBeInTheDocument();
  },
});
