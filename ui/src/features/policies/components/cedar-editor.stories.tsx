import { useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { CedarEditor } from "@/features/policies/components/cedar-editor.tsx";
import { describeCedarAction } from "@/features/policies/utils/cedar-action-description.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";

import type { ComponentProps } from "react";

// Holds the value, as a form does.
function StatefulCedarEditor({ value, onChange, ...props }: ComponentProps<typeof CedarEditor>) {
  const [current, setCurrent] = useState(value);
  return (
    <CedarEditor
      {...props}
      value={current}
      onChange={(changed) => {
        setCurrent(changed);
        onChange?.(changed);
      }}
    />
  );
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

// Expects the highlighted token with exactly this text in the color of the token of tokens.css. It
// waits, since CodeMirror parses the end of a long source after it has rendered.
async function expectColor(canvasElement: HTMLElement, text: string, token: string) {
  const element = await waitFor(() => {
    const found = Array.from(canvasElement.querySelectorAll(".cm-line span")).find(
      (span) => span.textContent === text,
    );
    if (!found) {
      throw new Error(`No highlighted token ${text}.`);
    }
    return found;
  });
  await expect(getComputedStyle(element).color).toBe(tokenColor(canvasElement, token));
}

// Waits until the list takes keys, which CodeMirror allows only a moment after it opened.
async function openList() {
  await screen.findByRole("listbox", { name: m.codeEditorCompletions() });
  await new Promise((resolve) => setTimeout(resolve, 100));
}

const meta = preview.meta({
  component: CedarEditor,
  args: { label: "Source", value: everyConstruct, onChange: fn() },
  render: (args) => <StatefulCedarEditor {...args} />,
});

// Every kind of token has its color.
export const Default = meta.story({
  play: async ({ args, canvas, canvasElement }) => {
    await canvas.findByRole("textbox", { name: args.label });

    await expectColor(canvasElement, "permit", "--color-syntax-keyword");
    await expectColor(canvasElement, '"admins"', "--color-syntax-string");
    await expectColor(canvasElement, "Group", "--color-syntax-type");
    await expectColor(canvasElement, "// End", "--color-syntax-comment");
    await expectColor(canvasElement, "principal", "--color-syntax-variable");
  },
});

export const ReadOnly = meta.story({
  args: { isReadOnly: true },
  play: async ({ args, canvas, canvasElement }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await expectColor(canvasElement, "permit", "--color-syntax-keyword");
  },
});

// The colors follow the typing, and a new line starts below the text of the last one.
export const Typing = meta.story({
  args: { value: "" },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("permit (principal, action, resource){Enter}  when {{{Enter}true");

    await expect(args.onChange).toHaveBeenLastCalledWith(
      "permit (principal, action, resource)\n  when {\n  true\n  }",
    );
    await expectColor(canvasElement, "true", "--color-syntax-keyword");
  },
});

// The skeleton of a statement, with the caret after principal, is one step of undo. From there on, the
// list opens for each part.
export const WritingStatement = meta.story({
  args: { value: "" },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "per");
    await openList();
    await userEvent.keyboard("{Enter}");
    const skeleton = "permit (\n  principal,\n  action,\n  resource\n);";
    await expect(args.onChange).toHaveBeenLastCalledWith(skeleton);

    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(codeEditorText(editor)).toBe("per");
    await userEvent.keyboard("m");
    await openList();
    await userEvent.keyboard("{Enter} ");
    await openList();
    // ==, and the types that a principal can have.
    await userEvent.keyboard("{Enter}");
    await openList();
    await userEvent.keyboard("{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      skeleton.replace("principal", 'principal == Identity::""'),
    );
    await userEvent.keyboard("a");
    await expect(args.onChange).toHaveBeenLastCalledWith(
      skeleton.replace("principal", 'principal == Identity::"a"'),
    );
  },
});

// Typing a part of its id finds an action, and the info beside the list describes it. The list stays
// open for the look and the accessibility check.
export const SuggestingActions = meta.story({
  args: { value: "permit (principal, action", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} == pull");
    await openList();

    const option = screen.getByRole("option", { selected: true });
    await expect(option).toHaveTextContent("repository:pull");
    const description = describeCedarAction("repository:pull")?.map(({ text }) => text);
    await expect(screen.getByText(description?.join("") ?? "")).toBeVisible();
    await expect(option).toHaveAccessibleDescription(/Anonymous.*distribution/);
  },
});

// Groups come first, with the actions in them as the info.
export const SuggestingActionGroups = meta.story({
  parameters: {
    a11y: {
      config: {
        rules: [
          // The arrow keys scroll the list from the editor, which keeps the focus. axe knows that only
          // of a combobox, which has a single line.
          { id: "scrollable-region-focusable", selector: ":not([role=listbox])" },
        ],
      },
    },
  },
  args: { value: "permit (principal, action", minLines: 16 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}{End}{/Control} in ");
    await openList();

    await expect(screen.getAllByRole("option")[0]).toHaveTextContent("apikey:create");
    await expect(screen.getByRole("option", { selected: true })).toHaveAccessibleDescription(
      new RegExp(m.cedarActionActions()),
    );
  },
});
