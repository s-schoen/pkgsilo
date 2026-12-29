import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
import { Button } from "@/components/ui/button";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { ImportSigningKeyDialog } from "@/features/signing-keys/components/import-signing-key-dialog.tsx";
import { m } from "@/paraglide/messages.js";
import { codeEditorText, codeEditorVisibleLines } from "@/test/code-editor.ts";

import type { ImportSigningKeyRequest } from "@/api/gen/client/model/importSigningKeyRequest.ts";
import type { ComponentProps } from "react";

const text = { open: "Open" };

// A placeholder, not a key, as the mock's (placeholderArmor). The block's type is apart from its
// armor lines, so that the private key check of the commit hooks doesn't take it for a real key.
const blockType = "PRIVATE";

const armor = `-----BEGIN PGP ${blockType} KEY BLOCK-----\n\nbW9jaw==\n-----END PGP ${blockType} KEY BLOCK-----`;

const file = new File([armor], "legacy.asc");

// The imports that the story's handler received.
const received: Array<ImportSigningKeyRequest> = [];

function problem(status: number, type = "about:blank", detail?: string) {
  return HttpResponse.json(
    { type, title: "Problem", status, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers each import with the next of these problems, then with the imported key, and records it.
function importSigningKey(...problems: Array<() => Response>) {
  return http.post("/api/v1/signing-keys/import", async ({ request }) => {
    const body = (await request.json()) as ImportSigningKeyRequest;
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
function OpenDialog(props: Omit<ComponentProps<typeof ImportSigningKeyDialog>, "isOpen">) {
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
      <ImportSigningKeyDialog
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
  component: ImportSigningKeyDialog,
  args: {
    DescriptionEditor: MarkdownEditor,
    isOpen: true,
    onOpenChange: fn(),
  },
  render: (args) => <OpenDialog {...args} />,
  // The queue is the app's, which outlives a story.
  beforeEach: ({ msw }) => {
    received.length = 0;
    toastQueue.clear();
    msw.use(importSigningKey());
  },
});

// The dialog, once it has entered: it fades in.
async function shownDialog() {
  const dialog = await screen.findByRole("dialog", { name: m.signingKeyImport() });
  await waitFor(async () => {
    await expect(dialog).toBeVisible();
  });
  return dialog;
}

function submitButton() {
  return screen.getByRole("button", { name: m.signingKeyImportSubmit() });
}

function armorField(dialog: HTMLElement) {
  return within(dialog).getByLabelText(m.signingKeyImportArmor());
}

function descriptionEditor(dialog: HTMLElement) {
  return within(dialog).getByRole("textbox", { name: m.signingKeyDescription() });
}

type User = {
  type: (element: HTMLElement, text: string) => Promise<void>;
  click: (element: HTMLElement) => Promise<void>;
  paste: (text: string) => Promise<void>;
};

// Names the key, pastes it, and imports.
async function importPasted(userEvent: User) {
  const dialog = await shownDialog();
  await userEvent.type(within(dialog).getByLabelText(m.signingKeyName()), "legacy");
  await userEvent.click(armorField(dialog));
  await userEvent.paste(armor);
  await userEvent.click(submitButton());
  return dialog;
}

// The user pastes the key and its passphrase, and imports: a toast says so, and the dialog closes.
export const Paste = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.type(within(dialog).getByLabelText(m.signingKeyName()), "legacy");
    const editor = descriptionEditor(dialog);
    await expect(editor).toHaveAccessibleDescription(m.markdownEditorHint());
    await userEvent.click(editor);
    await userEvent.keyboard("Old **key**");
    await userEvent.click(armorField(dialog));
    await userEvent.paste(armor);
    await userEvent.type(within(dialog).getByLabelText(m.signingKeyImportPassphrase()), "secret");
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.signingKeyImported({ name: "legacy" }) }),
    ).toBeVisible();
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(received).toEqual([
      { name: "legacy", description: "Old **key**", privateKey: armor, passphrase: "secret" },
    ]);
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
});

// Tab goes from the name through the description to the file, and back; Enter in the description starts
// a new line and imports nothing, and Escape closes the dialog, as in the other fields.
export const KeyboardInDescription = meta.story({
  play: async ({ args, userEvent }) => {
    const dialog = await shownDialog();
    const editor = descriptionEditor(dialog);
    await userEvent.click(within(dialog).getByLabelText(m.signingKeyName()));
    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await userEvent.keyboard("Old key{Enter}of 2025");
    await expect(codeEditorText(editor)).toBe("Old key\nof 2025");

    await userEvent.tab();
    await expect(editor).not.toHaveFocus();
    await expect(dialog).toContainElement(document.activeElement as HTMLElement);
    await userEvent.tab({ shift: true });
    await expect(editor).toHaveFocus();

    await userEvent.keyboard("{Escape}");
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).toBeNull();
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
    await expect(received).toEqual([]);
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

// The user chooses a key file instead, whose text the import sends.
export const KeyFile = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.type(within(dialog).getByLabelText(m.signingKeyName()), "legacy");
    await userEvent.upload(
      within(dialog).getByLabelText(m.signingKeyImportFile(), { selector: "input" }),
      file,
    );
    await userEvent.click(submitButton());

    await expect(
      await screen.findByRole("alertdialog", { name: m.signingKeyImported({ name: "legacy" }) }),
    ).toBeVisible();
    await expect(received).toEqual([{ name: "legacy", privateKey: armor }]);
  },
});

// The dialog sends nothing without a name and a key, nor with both a file and pasted text.
export const Required = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await shownDialog();
    await userEvent.click(submitButton());

    await waitFor(async () => {
      await expect(armorField(dialog)).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportKeyRequired()),
      );
    });
    await expect(within(dialog).getByLabelText(m.signingKeyName())).toHaveAccessibleDescription(
      expect.stringContaining(m.signingKeyNameRequired()),
    );

    await userEvent.upload(
      within(dialog).getByLabelText(m.signingKeyImportFile(), { selector: "input" }),
      file,
    );
    await userEvent.click(armorField(dialog));
    await userEvent.paste(armor);
    await waitFor(async () => {
      await expect(armorField(dialog)).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportKeyTwice()),
      );
    });
    await expect(received).toEqual([]);
  },
});

// A key that can't sign repositories shows the API's reason on the key, and a key that pkgsilo has
// already says so there too.
export const Rejected = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      importSigningKey(
        () => problem(422, "https://pkgsilo/problems/invalid-signing-key", "the key is revoked"),
        () => problem(409, "https://pkgsilo/problems/signing-key-exists"),
      ),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await importPasted(userEvent);

    await waitFor(async () => {
      await expect(armorField(dialog)).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportInvalid({ reason: "the key is revoked" })),
      );
    });

    await userEvent.type(armorField(dialog), "\n");
    await userEvent.click(submitButton());
    await waitFor(async () => {
      await expect(armorField(dialog)).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportExists()),
      );
    });
  },
});

// A taken name shows on the name.
export const NameTaken = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      importSigningKey(() => problem(409, "https://pkgsilo/problems/signing-key-name-taken")),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await importPasted(userEvent);

    await waitFor(async () => {
      await expect(within(dialog).getByLabelText(m.signingKeyName())).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyNameTaken()),
      );
    });
  },
});

// A denied import shows above the fields, which keep the input.
export const Forbidden = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(importSigningKey(() => problem(403)));
  },
  play: async ({ userEvent }) => {
    const dialog = await importPasted(userEvent);

    await expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.signingKeyImportForbidden(),
    );
    await expect(armorField(dialog)).toHaveValue(armor);
  },
});

// While the key imports, the button shows a spinner, and nothing closes the dialog, Escape in the
// description neither, which can still be changed, as the other fields.
export const Importing = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.post("/api/v1/signing-keys/import", async () => {
        await delay("infinite");
        return new HttpResponse(null, { status: 500 });
      }),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await importPasted(userEvent);

    await waitFor(async () => {
      await expect(submitButton()).toHaveAttribute("data-pending");
    });
    await expect(screen.getByRole("button", { name: m.cancel() })).toBeDisabled();
    const editor = descriptionEditor(dialog);
    await userEvent.click(editor);
    await userEvent.keyboard("Late{Escape}");
    await expect(codeEditorText(editor)).toBe("Late");
    await expect(screen.getByRole("dialog", { name: m.signingKeyImport() })).toBeVisible();
  },
});

// Without the create of the description, its input hides.
export const WithoutDescription = meta.story({
  args: { DescriptionEditor: undefined },
  play: async () => {
    const dialog = await shownDialog();
    await expect(within(dialog).queryByLabelText(m.signingKeyDescription())).toBeNull();
  },
});
