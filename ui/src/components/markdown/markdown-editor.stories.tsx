import { useState } from "react";
import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { MarkdownEditor } from "@/components/markdown/markdown-editor.tsx";
import { Button } from "@/components/ui/button";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";

import type { ComponentProps } from "react";

const text = { before: "Before", after: "After" };

const everySyntax = `# Stable packages

For **bold servers** and *italic desktops*, ~~struck workstations~~.
See [the handbook](https://example.com/handbook) or https://example.com/status.

- Run \`apt update\` first
- [x] Signed

1. Install

> Quoted

\`\`\`sh
apt install pkgsilo
\`\`\`

| Suite  | Support |
| ------ | ------- |
| stable | 5 years |

H~2~O, x^2^ and :smile:
`;

// Holds the value, as a form does.
function StatefulMarkdownEditor({
  value,
  onChange,
  ...props
}: ComponentProps<typeof MarkdownEditor>) {
  const [current, setCurrent] = useState(value);
  return (
    <MarkdownEditor
      {...props}
      value={current}
      onChange={(changed) => {
        setCurrent(changed);
        onChange?.(changed);
      }}
    />
  );
}

// The style of the innermost element around the first piece of the text that is exactly this. A piece without
// a look of its own shares its element with the text around it: find it by a part of that.
async function styleOf(editor: HTMLElement, piece: string) {
  const element = await waitFor(() => {
    const walker = document.createTreeWalker(editor, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const { textContent, parentElement } = walker.currentNode;
      if (parentElement && textContent === piece) {
        return parentElement;
      }
    }
    throw new Error(`No piece ${piece}.`);
  });
  return getComputedStyle(element);
}

// The color that a token of tokens.css has in the story's scheme.
function tokenColor(canvasElement: HTMLElement, token: string) {
  const probe = document.createElement("span");
  probe.style.color = `var(${token})`;
  canvasElement.append(probe);
  const { color } = getComputedStyle(probe);
  probe.remove();
  return color;
}

const meta = preview.meta({
  component: MarkdownEditor,
  args: { label: "Description", value: "", onChange: fn(), minLines: 4, maxLines: 20 },
  render: (args) => <StatefulMarkdownEditor {...args} />,
});

// The hint below tells that the editor takes Markdown, and describes it.
export const Default = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect(canvas.getByText(m.markdownEditorHint())).toBeVisible();
    await expect(editor).toHaveAccessibleDescription(m.markdownEditorHint());

    await userEvent.type(editor, 'It\'s (a) "test"');
    await expect(args.onChange).toHaveBeenLastCalledWith('It\'s (a) "test"');
  },
});

export const Highlighting = meta.story({
  args: { value: everySyntax, maxLines: undefined },
  play: async ({ args, canvas, canvasElement }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const color = async (piece: string) => (await styleOf(editor, piece)).color;
    const normal = tokenColor(canvasElement, "--color-text");
    const link = tokenColor(canvasElement, "--color-text-accent");
    const code = tokenColor(canvasElement, "--color-syntax-string");
    const marker = tokenColor(canvasElement, "--color-text-tertiary");

    const heading = await styleOf(editor, " Stable packages");
    await expect([heading.fontWeight, heading.color]).toEqual(["700", normal]);
    const bold = await styleOf(editor, "bold servers");
    await expect([bold.fontWeight, bold.color]).toEqual(["700", normal]);
    const italic = await styleOf(editor, "italic desktops");
    await expect([italic.fontStyle, italic.color]).toEqual(["italic", normal]);
    const struck = await styleOf(editor, "struck workstations");
    await expect([struck.textDecorationLine, struck.color]).toEqual(["line-through", normal]);

    await expect(await color("the handbook")).toBe(link);
    await expect(await color("https://example.com/handbook")).toBe(link);
    await expect(await color("https://example.com/status")).toBe(link);
    await expect(await color("apt update")).toBe(code);
    await expect(await color("apt install pkgsilo")).toBe(code);
    for (const piece of ["#", "**", "*", "~~", "[", "`", "-", "[x]", "1.", ">", "```"]) {
      await expect([piece, await color(piece)]).toEqual([piece, marker]);
    }

    // GFM has no subscript, superscript or emoji codes: the line is one piece without a look.
    const plain = await styleOf(editor, "H~2~O, x^2^ and :smile:");
    await expect(plain.color).toBe(normal);
  },
});

// Enter continues a list with its next number, and ends it on an empty item.
export const ContinuesLists = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "- one{Enter}");
    await expect(codeEditorText(editor)).toBe("- one\n- ");
    await userEvent.keyboard("{Enter}");
    await expect(codeEditorText(editor)).toBe("- one\n");

    await userEvent.keyboard("{Enter}1. first{Enter}second{Enter}");
    await expect(codeEditorText(editor)).toBe("- one\n\n1. first\n2. second\n3. ");
    await userEvent.keyboard("{Enter}end");
    await expect(args.onChange).toHaveBeenLastCalledWith("- one\n\n1. first\n2. second\nend");
  },
});

// The next task starts unchecked.
export const ContinuesTasks = meta.story({
  args: { value: "- [x] done" },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{End}{/Control}{Enter}");
    await expect(codeEditorText(editor)).toBe("- [x] done\n- [ ] ");
    await userEvent.keyboard("{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith("- [x] done\n");
  },
});

// A quote can have an empty line between its paragraphs, so only the second one ends it.
export const ContinuesQuotes = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "> one{Enter}");
    await expect(codeEditorText(editor)).toBe("> one\n> ");
    await userEvent.keyboard("{Enter}");
    await expect(codeEditorText(editor)).toBe("> one\n>\n> ");
    await userEvent.keyboard("{Enter}end");
    await expect(args.onChange).toHaveBeenLastCalledWith("> one\n\nend");
  },
});

// Backspace right after a marker removes it; the text of the item before may go on there.
export const BackspaceRemovesMarker = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "> {Backspace}");
    await expect(args.onChange).toHaveBeenLastCalledWith("");
    await userEvent.keyboard("- [[ ] {Backspace}");
    await expect(args.onChange).toHaveBeenLastCalledWith("");
    await userEvent.keyboard("- one{Enter}{Backspace}");
    await expect(args.onChange).toHaveBeenLastCalledWith("- one\n  ");
  },
});

// A URL makes the selected text a link. Without a selection, it's pasted as it is, as any other text.
export const PastesLinks = meta.story({
  args: { value: "handbook" },
  play: async ({ args, canvas, userEvent }) => {
    const url = "https://example.com/";
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}a{/Control}");
    await userEvent.paste(url);
    await expect(args.onChange).toHaveBeenLastCalledWith(`[handbook](${url})`);

    await userEvent.keyboard("{Control>}{End}{/Control} ");
    await userEvent.paste(url);
    await expect(args.onChange).toHaveBeenLastCalledWith(`[handbook](${url}) ${url}`);

    await userEvent.keyboard("{Control>}a{/Control}");
    await userEvent.paste("other text");
    await expect(args.onChange).toHaveBeenLastCalledWith("other text");
    await userEvent.keyboard("{Control>}a{/Control}");
    await userEvent.paste(`${url} is a site\nof ours`);
    await expect(args.onChange).toHaveBeenLastCalledWith(`${url} is a site\nof ours`);
  },
});

// In code, a link would be text, so the URL takes the place of the selection.
export const PastesUrlsInCode = meta.story({
  args: { value: "`old`" },
  play: async ({ args, canvas, userEvent }) => {
    const url = "https://example.com/";
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{Home}{/Control}{ArrowRight}");
    await userEvent.keyboard("{Shift>}{ArrowRight}{ArrowRight}{ArrowRight}{/Shift}");
    await userEvent.paste(url);
    await expect(args.onChange).toHaveBeenLastCalledWith(`\`${url}\``);
  },
});

// Ctrl+B starts and ends bold while typing, also after a space.
export const BoldWhileTyping = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.type(await canvas.findByRole("textbox", { name: args.label }), "a ");
    await userEvent.keyboard("{Control>}b{/Control}bold {Control>}b{/Control}rest");
    await expect(args.onChange).toHaveBeenLastCalledWith("a **bold** rest");
  },
});

// Ctrl+B and Ctrl+I format the selection, which stays, and take it back. Undo does so in one step.
export const BoldAndItalic = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.type(await canvas.findByRole("textbox", { name: args.label }), "a word");
    await userEvent.keyboard("{Shift>}{Control>}{ArrowLeft}{/Control}{/Shift}");

    await userEvent.keyboard("{Control>}b{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a **word**");
    await userEvent.keyboard("{Control>}i{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a ***word***");
    await userEvent.keyboard("{Control>}b{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a *word*");
    await userEvent.keyboard("{Control>}i{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a word");

    await userEvent.keyboard("{Control>}b{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a **word**");
    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("a word");
  },
});

// Ctrl+/ writes no comment, which the page would show as text.
export const NoComments = meta.story({
  args: { value: "text" },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}/{/Control}{Alt>}{Shift>}A{/Shift}{/Alt}");
    await expect(args.onChange).not.toHaveBeenCalled();
  },
});

// Tab and Shift+Tab leave the editor, also in a list.
export const KeyboardFocus = meta.story({
  args: { value: "- one" },
  render: (args) => (
    <div style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}>
      <Button>{text.before}</Button>
      <StatefulMarkdownEditor {...args} />
      <Button>{text.after}</Button>
    </div>
  ),
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.click(editor);
    await userEvent.tab();
    await expect(canvas.getByRole("button", { name: text.after })).toHaveFocus();
    await userEvent.tab({ shift: true });
    await expect(editor).toHaveFocus();
    await userEvent.tab({ shift: true });
    await expect(canvas.getByRole("button", { name: text.before })).toHaveFocus();
    await expect(args.onChange).not.toHaveBeenCalled();
  },
});

// The error shows with the hint, and both describe the editor.
export const Invalid = meta.story({
  args: { value: "text", isInvalid: true, errorMessage: "The description is too long." },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect(canvas.getByText(m.markdownEditorHint())).toBeVisible();
    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(editor).toHaveAccessibleDescription(
      `${m.markdownEditorHint()} ${args.errorMessage}`,
    );
  },
});

// A read-only text keeps its look, but no key or paste changes it, as while a form saves it.
export const ReadOnly = meta.story({
  args: { value: "- **one**", isReadOnly: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect((await styleOf(editor, "one")).fontWeight).toBe("700");
    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{End}{/Control}{Enter}{Backspace}");
    await userEvent.keyboard("{Control>}a{/Control}{Control>}b{/Control}{Control>}i{/Control}");
    await userEvent.paste("https://example.com/");

    await expect(args.onChange).not.toHaveBeenCalled();
    await expect(codeEditorText(editor)).toBe("- **one**");
  },
});
