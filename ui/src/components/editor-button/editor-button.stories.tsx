import { useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { EditorButton } from "@/components/editor-button/editor-button.tsx";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { onDemand } from "@/lib/on-demand.ts";
import { m } from "@/paraglide/messages.js";

import type { MarkdownEditor } from "@/components/markdown/markdown-editor.tsx";

const text = { edit: "Edit", label: "Description" };

type EditorModule = { MarkdownEditor: typeof MarkdownEditor };

const loadEditor = async () => import("@/components/markdown/markdown-editor.tsx");
const importEditor = fn<() => Promise<EditorModule>>();

// A button that opens the Markdown editor in its place, with a module that hasn't loaded yet.
function EditorButtonDemo() {
  const [editor] = useState(() => onDemand(importEditor));
  const [Editor, setEditor] = useState<EditorModule["MarkdownEditor"]>();
  const [value, setValue] = useState("");

  return (
    <>
      {Editor === undefined ? (
        <EditorButton
          editor={editor}
          variant="secondary"
          onPress={(module) => {
            setEditor(() => module.MarkdownEditor);
          }}
        >
          {text.edit}
        </EditorButton>
      ) : (
        <Editor label={text.label} value={value} onChange={setValue} />
      )}
      <Toaster />
    </>
  );
}

const meta = preview.meta({
  component: EditorButtonDemo,
  beforeEach: () => {
    // The queue is the app's, which outlives a story.
    toastQueue.clear();
    importEditor.mockReset();
    importEditor.mockImplementation(loadEditor);
  },
});

// A press opens the editor once its module has loaded.
export const Opens = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: text.edit }));

    await expect(await canvas.findByRole("textbox", { name: text.label })).toBeVisible();
    await expect(importEditor).toHaveBeenCalledOnce();
  },
});

// Pressed before the module has loaded, the button shows its spinner.
export const Loading = meta.story({
  beforeEach: () => {
    importEditor.mockReturnValue(new Promise(() => {}));
  },
  play: async ({ canvas, userEvent }) => {
    const button = canvas.getByRole("button", { name: text.edit });
    await userEvent.click(button);

    await expect(button).toHaveAttribute("data-pending", "true");
    await expect(button).toHaveFocus();
  },
});

// The load fails: a toast says so, and the next press loads the module again.
export const Failed = meta.story({
  beforeEach: () => {
    importEditor.mockRejectedValue(new Error("The file is gone."));
  },
  play: async ({ canvas, userEvent }) => {
    const button = canvas.getByRole("button", { name: text.edit });
    await userEvent.click(button);

    await waitFor(async () => {
      await expect(screen.getByRole("alertdialog", { name: m.editorLoadFailed() })).toBeVisible();
    });
    await expect(button).not.toHaveAttribute("data-pending");

    importEditor.mockImplementation(loadEditor);
    await userEvent.click(button);
    await expect(await canvas.findByRole("textbox", { name: text.label })).toBeVisible();
  },
});
