import { useEffect, useRef, useState } from "react";
import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import { CodeEditor } from "@/components/ui/code-editor";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";

import type { CodeEditorHandle } from "@/components/ui/code-editor";
import type { ComponentProps } from "react";

const policy = 'permit (\n  principal in Group::"admins",\n  action,\n  resource\n);';
const text = {
  before: "Before",
  after: "After",
  focus: "Focus the editor",
  append: "Append",
  replace: "Replace",
};

function lines(count: number) {
  return Array.from({ length: count }, (_, index) => `// Line ${index + 1}`).join("\n");
}

// Holds the value, as a form does.
function StatefulCodeEditor({ value, onChange, ...props }: ComponentProps<typeof CodeEditor>) {
  const [current, setCurrent] = useState(value);
  return (
    <CodeEditor
      {...props}
      value={current}
      onChange={(changed) => {
        setCurrent(changed);
        onChange?.(changed);
      }}
    />
  );
}

function scroller(canvasElement: HTMLElement) {
  const element = canvasElement.querySelector<HTMLElement>(".cm-scroller");
  if (!element) {
    throw new Error("The editor has no scroller.");
  }
  return element;
}

const meta = preview.meta({
  component: CodeEditor,
  args: { label: "Source", value: "", onChange: fn() },
  render: (args) => <StatefulCodeEditor {...args} />,
});

// The user types several lines, which get their numbers.
export const Default = meta.story({
  args: { value: policy },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect(canvasElement.querySelector(".cm-lineNumbers")).toHaveTextContent("12345");

    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{End}{/Control}{Enter}// end");

    await expect(args.onChange).toHaveBeenLastCalledWith(`${policy}\n// end`);
    await waitFor(() =>
      expect(canvasElement.querySelector(".cm-lineNumbers")).toHaveTextContent("123456"),
    );
  },
});

// CodeMirror's CSS applies, but from an adopted stylesheet: the UI's Content-Security-Policy blocks a
// <style>, which Storybook wouldn't notice, since it sends no policy.
export const StylesWithoutStyleElement = meta.story({
  args: { value: policy },
  play: async ({ args, canvas, canvasElement }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const styleElements = Array.from(document.querySelectorAll("style"), (style) =>
      String(style.textContent),
    );

    await expect(styleElements.filter((css) => css.includes(".cm-"))).toEqual([]);
    // CodeMirror's own rules, then the theme's.
    await expect(getComputedStyle(scroller(canvasElement)).display).toBe("flex");
    await expect(getComputedStyle(editor).whiteSpace).toBe("pre");
    await expect(getComputedStyle(editor).fontFamily).toMatch(/mono/i);
  },
});

// Undo takes back what the user typed, and redo brings it again.
export const UndoAndRedo = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "permit");
    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("");

    await userEvent.keyboard("{Control>}y{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("permit");
  },
});

// The bracket at the caret and its partner stand out. The editor closes no bracket by itself.
export const BracketMatching = meta.story({
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "permit (");
    await expect(args.onChange).toHaveBeenLastCalledWith("permit (");
    await expect(canvasElement.querySelector(".cm-nonmatchingBracket")).toHaveTextContent("(");

    await userEvent.keyboard("principal)");
    await waitFor(() =>
      expect(canvasElement.querySelectorAll(".cm-matchingBracket")).toHaveLength(2),
    );
  },
});

// Tab and Shift+Tab move the focus, as in every field, and write nothing.
export const KeyboardFocus = meta.story({
  args: { value: policy },
  render: (args) => (
    <div style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}>
      <Button>{text.before}</Button>
      <StatefulCodeEditor {...args} />
      <Button>{text.after}</Button>
    </div>
  ),
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const before = canvas.getByRole("button", { name: text.before });

    await userEvent.click(before);
    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await userEvent.tab();
    await expect(canvas.getByRole("button", { name: text.after })).toHaveFocus();

    await userEvent.tab({ shift: true });
    await expect(editor).toHaveFocus();
    await userEvent.tab({ shift: true });
    await expect(before).toHaveFocus();
    await expect(args.onChange).not.toHaveBeenCalled();
  },
});

// A click on the label focuses the editor, and onBlur reports when the focus leaves.
export const LabelFocusesEditor = meta.story({
  args: { onBlur: fn() },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByText(args.label));
    await expect(await canvas.findByRole("textbox", { name: args.label })).toHaveFocus();
    await expect(args.onBlur).not.toHaveBeenCalled();

    await userEvent.tab();
    await expect(args.onBlur).toHaveBeenCalledOnce();
  },
});

// A parent focuses the editor through its ref.
export const FocusThroughRef = meta.story({
  render: function Render(args) {
    const editor = useRef<CodeEditorHandle>(null);
    return (
      <div style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}>
        <Button onPress={() => editor.current?.focus()}>{text.focus}</Button>
        <StatefulCodeEditor {...args} ref={editor} />
      </div>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: text.focus }));

    await expect(canvas.getByRole("textbox", { name: args.label })).toHaveFocus();
  },
});

// A parent may focus the editor as soon as both render, as an edit mode does, when CodeMirror's view
// doesn't exist yet.
export const FocusOnMount = meta.story({
  render: function Render(args) {
    const editor = useRef<CodeEditorHandle>(null);
    useEffect(() => {
      editor.current?.focus();
    }, []);
    return <StatefulCodeEditor {...args} ref={editor} />;
  },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await waitFor(() => expect(editor).toHaveFocus());
  },
});

// A parent adds text at the end through the ref: undo takes back all of it and nothing else, even right
// after the user has typed.
export const AppendThroughRef = meta.story({
  render: function Render(args) {
    const editor = useRef<CodeEditorHandle>(null);
    return (
      <div style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}>
        <Button
          onPress={() => {
            editor.current?.append(policy);
            editor.current?.focus();
          }}
        >
          {text.append}
        </Button>
        <StatefulCodeEditor {...args} ref={editor} />
      </div>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "// a");
    await userEvent.click(canvas.getByRole("button", { name: text.append }));
    await expect(args.onChange).toHaveBeenLastCalledWith(`// a${policy}`);
    await expect(editor).toHaveFocus();

    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("// a");
    await userEvent.keyboard("{Control>}y{/Control}!");
    await expect(args.onChange).toHaveBeenLastCalledWith(`// a${policy}!`);
  },
});

// A parent replaces the text, as a refetch does: the user's undo takes back what they typed after it,
// but never the replacement.
export const ChangedFromOutside = meta.story({
  args: { value: "// old" },
  render: function Render({ onChange, ...args }) {
    const [value, setValue] = useState(args.value);
    return (
      <div style={{ display: "grid", gap: "var(--space-2)", justifyItems: "start" }}>
        <Button onPress={() => setValue(policy)}>{text.replace}</Button>
        <CodeEditor
          {...args}
          value={value}
          onChange={(changed) => {
            setValue(changed);
            onChange?.(changed);
          }}
        />
      </div>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.click(canvas.getByRole("button", { name: text.replace }));
    await waitFor(() => expect(codeEditorText(editor)).toBe(policy));

    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(codeEditorText(editor)).toBe(policy);
    await expect(args.onChange).not.toHaveBeenCalled();

    await userEvent.keyboard("{Control>}{End}{/Control}x");
    await expect(args.onChange).toHaveBeenLastCalledWith(`${policy}x`);
    await userEvent.keyboard("{Control>}zz{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith(policy);
    await expect(codeEditorText(editor)).toBe(policy);
  },
});

// Without text, the editor is as high as its fewest lines, and a click anywhere in it focuses it.
export const FewestLines = meta.story({
  args: { minLines: 8, maxLines: 12 },
  play: async ({ args, canvas, canvasElement }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const line = canvasElement.querySelector(".cm-line")?.getBoundingClientRect().height ?? 0;

    await expect(line).toBeGreaterThan(0);
    await expect(editor.clientHeight / line).toBeGreaterThan(8);
    await expect(editor.clientHeight / line).toBeLessThan(9);
    await expect(editor.clientHeight).toBe(scroller(canvasElement).clientHeight);
  },
});

// Beyond the most lines, the text scrolls inside the editor.
export const MostLines = meta.story({
  args: { value: lines(40), minLines: 8, maxLines: 12 },
  play: async ({ args, canvas, canvasElement }) => {
    await canvas.findByRole("textbox", { name: args.label });
    const line = canvasElement.querySelector(".cm-line")?.getBoundingClientRect().height ?? 0;
    const { clientHeight, scrollHeight } = scroller(canvasElement);

    await expect(clientHeight / line).toBeGreaterThan(12);
    await expect(clientHeight / line).toBeLessThan(13);
    await expect(scrollHeight).toBeGreaterThan(clientHeight);
  },
});

// Without maxLines, the editor shows the whole text.
export const EveryLine = meta.story({
  args: { value: lines(40) },
  play: async ({ args, canvas, canvasElement }) => {
    await canvas.findByRole("textbox", { name: args.label });
    const { clientHeight, scrollHeight } = scroller(canvasElement);

    await waitFor(() => expect(canvas.getByText("// Line 40")).toBeInTheDocument());
    await expect(scrollHeight).toBe(clientHeight);
  },
});

// A long line scrolls instead of wrapping, below the line numbers, which stay.
export const LongLine = meta.story({
  args: { value: `// ${"A long comment. ".repeat(30)}` },
  render: (args) => (
    <div style={{ inlineSize: "20rem" }}>
      <StatefulCodeEditor {...args} />
    </div>
  ),
  play: async ({ args, canvas, canvasElement }) => {
    await canvas.findByRole("textbox", { name: args.label });
    const element = scroller(canvasElement);
    const gutters = canvasElement.querySelector(".cm-gutters");
    const start = gutters?.getBoundingClientRect().left;

    await expect(canvasElement.querySelectorAll(".cm-line")).toHaveLength(1);
    await expect(element.scrollWidth).toBeGreaterThan(element.clientWidth);
    element.scrollLeft = 200;
    await expect(gutters?.getBoundingClientRect().left).toBe(start);
    await expect(getComputedStyle(gutters as Element).backgroundColor).not.toBe("rgba(0, 0, 0, 0)");
  },
});

// The label names the editor without showing, where a heading shows the name already.
export const LabelHidden = meta.story({
  args: { isLabelHidden: true },
  play: async ({ args, canvas }) => {
    await expect(await canvas.findByRole("textbox", { name: args.label })).toBeInTheDocument();
    await expect(canvas.queryByText(args.label)).not.toBeInTheDocument();
  },
});

export const WithDescription = meta.story({
  args: { description: "The policy in Cedar." },
  play: async ({ args, canvas }) => {
    await expect(
      await canvas.findByRole("textbox", { name: args.label }),
    ).toHaveAccessibleDescription(args.description ?? "");
  },
});

// An invalid editor shows its error, which describes it together with the description.
export const Invalid = meta.story({
  args: {
    value: "permit (",
    description: "The policy in Cedar.",
    isInvalid: true,
    errorMessage: "The source doesn't parse.",
  },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(editor).toBeInvalid();
    await expect(editor).toHaveAccessibleDescription(`${args.description} ${args.errorMessage}`);
  },
});

// The keyboard reaches a read-only text, but changes nothing.
export const ReadOnly = meta.story({
  args: { value: policy, isReadOnly: true },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await userEvent.keyboard("x{Enter}{Backspace}");

    await expect(args.onChange).not.toHaveBeenCalled();
    await expect(editor.querySelectorAll(".cm-line")).toHaveLength(5);
  },
});

// A screen reader hears that a selection is gone, in the language of the UI.
export const AnnouncesInLocale = meta.story({
  args: { value: policy },
  globals: { locale: "de" },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}a{/Control}{Backspace}");

    await expect(args.onChange).toHaveBeenLastCalledWith("");
    await waitFor(() =>
      expect(canvasElement.querySelector(".cm-announced")).toHaveTextContent(
        m.codeEditorSelectionDeleted({}, { locale: "de" }),
      ),
    );
  },
});
