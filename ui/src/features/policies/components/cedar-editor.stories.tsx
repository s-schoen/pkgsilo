import { useState } from "react";
import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { CedarEditor } from "@/features/policies/components/cedar-editor.tsx";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";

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
    await userEvent.keyboard("permit (principal, action, resource){Enter}  when {{{Enter}true };");

    await expect(args.onChange).toHaveBeenLastCalledWith(
      "permit (principal, action, resource)\n  when {\n  true };",
    );
    await expectColor(canvasElement, "true", "--color-syntax-keyword");
  },
});
