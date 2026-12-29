import { __iconNode as keyIcon } from "@tabler/icons-react/icons/IconKey";
import { EditorState } from "@uiw/react-codemirror";
import { useEffect, useRef, useState } from "react";
import { expect, fn, screen, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { Button } from "@/components/ui/button";
import {
  CodeEditor,
  codeEditorData,
  codeEditorHints,
  codeEditorHover,
  codeEditorProblems,
} from "@/components/ui/code-editor";
import { m } from "@/paraglide/messages.js";
import {
  codeEditorHintTexts,
  codeEditorPointer,
  codeEditorProblemTexts,
  codeEditorText,
} from "@/test/code-editor.ts";

import type { CodeEditorCompletion, CodeEditorHandle } from "@/components/ui/code-editor";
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

// The words that a sample language suggests. Two have an icon and an info.
const suggestions: Array<CodeEditorCompletion> = [
  { label: "alpha", detail: "first", icon: keyIcon, info: "The first letter." },
  { label: "alphabet", detail: "all", icon: keyIcon, info: "All letters." },
  { label: "beta" },
];
const languageData = [{ autocomplete: suggestions, commentTokens: { line: "//" } }];
const words = [EditorState.languageData.of(() => languageData)];

// A sample language that shows what a word in capitals stands for, once its data says so.
const meanings = codeEditorData<ReadonlyMap<string, string>>(new Map());
const abbreviations = [
  meanings.extension,
  codeEditorHints((state) =>
    Array.from(state.doc.toString().matchAll(/[A-Z]+/g)).flatMap(({ 0: word, index }) => {
      const meaning = meanings.read(state).get(word);
      return meaning === undefined ? [] : [{ position: index + word.length, text: meaning }];
    }),
  ),
];
const noMeanings = meanings.of(new Map());
const someMeanings = meanings.of(new Map([["ID", "identifier"]]));

// A sample language that tells the length of a word, but of none with fewer than five letters.
const wordLengths = [
  codeEditorHover((state, position) => {
    const word = state.wordAt(position);
    if (word === null || word.to - word.from < 5) {
      return undefined;
    }
    const content = document.createElement("p");
    content.style.margin = "0";
    content.append(`${state.sliceDoc(word.from, word.to)}: ${"a long text ".repeat(20)}`);
    return { from: word.from, to: word.to, content };
  }),
];

// A sample language with an error for each "bad" and a warning for each "odd", unless its data allows them.
const allowed = codeEditorData<ReadonlySet<string>>(new Set());
const spelling = [
  allowed.extension,
  codeEditorProblems(
    (state) =>
      Array.from(state.doc.toString().matchAll(/\b(?:bad|odd)\b/g))
        .filter(([word]) => !allowed.read(state).has(word))
        .map(({ 0: word, index }) => ({
          from: index,
          to: index + word.length,
          severity: word === "bad" ? "error" : "warning",
          message: `The word is ${word}.`,
        })),
    [allowed],
  ),
];
const nothingAllowed = allowed.of(new Set());
const oddAllowed = allowed.of(new Set(["odd"]));

// Waits for the check, which comes only after a pause.
function waitForCheck(assertion: () => Promise<void>) {
  return waitFor(assertion, { timeout: 3000 });
}

// Waits until the list takes keys, which CodeMirror allows only a moment after it opened.
async function openList() {
  const list = await screen.findByRole("listbox", { name: m.codeEditorCompletions() });
  await new Promise((resolve) => setTimeout(resolve, 100));
  return list;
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
    await expect(editor).toHaveAttribute("spellcheck", "false");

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

// Brackets and quotes close by themselves, and typing the closing one goes past it.
export const ClosingBrackets = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "(");
    await expect(args.onChange).toHaveBeenLastCalledWith("()");
    await userEvent.keyboard('"a"');
    await expect(args.onChange).toHaveBeenLastCalledWith('("a")');
    await userEvent.keyboard(");");
    await expect(args.onChange).toHaveBeenLastCalledWith('("a");');
  },
});

// The bracket at the caret and its partner stand out.
export const BracketMatching = meta.story({
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.type(editor, "permit (principal){Backspace}");
    await expect(args.onChange).toHaveBeenLastCalledWith("permit (principal");
    await userEvent.keyboard("{Home}{Control>}{ArrowRight}{/Control}{ArrowRight}");
    await expect(canvasElement.querySelector(".cm-nonmatchingBracket")).toHaveTextContent("(");

    await userEvent.keyboard("{End})");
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

// The language's suggestions open while typing, with their icons and the info of the selected one, and
// reach past the editor. The arrow keys select one, and Enter picks it.
export const Suggestions = meta.story({
  args: { extensions: words },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "al");
    const list = await openList();

    await expect(screen.getAllByRole("option")).toHaveLength(2);
    await expect(list.querySelectorAll("svg")).toHaveLength(2);
    await expect(screen.getByText("The first letter.")).toBeVisible();
    await userEvent.keyboard("{ArrowDown}");
    await expect(screen.getByRole("option", { selected: true })).toHaveTextContent("alphabet");
    await expect(screen.getByRole("option", { selected: true })).toHaveAccessibleDescription(
      "All letters.",
    );
    await waitFor(() => {
      const row = screen.getByRole("option", { selected: true }).getBoundingClientRect();
      const hit = document.elementFromPoint(row.left + row.width / 2, row.top + row.height / 2);
      return expect(list.contains(hit)).toBe(true);
    });

    await userEvent.keyboard("{Enter}");
    await expect(args.onChange).toHaveBeenLastCalledWith("alphabet");
    await expect(canvasElement.querySelector(".cm-tooltip")).not.toBeInTheDocument();
  },
});

// The list stays open for the look and the accessibility check. Ctrl+Space opens it anywhere, and an
// entry without an icon keeps the indent.
export const OpenSuggestions = meta.story({
  args: { extensions: words, minLines: 14 },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>} {/Control}");
    await openList();

    const [first, , last] = screen.getAllByRole("option");
    const start = (option?: HTMLElement) =>
      option?.querySelector(".cm-completionLabel")?.getBoundingClientRect().left;
    await expect(last).toHaveTextContent("beta");
    await expect(start(last)).toBe(start(first));
  },
});

// A click picks a suggestion too, and the editor keeps the focus.
export const PickWithPointer = meta.story({
  args: { extensions: words },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "al");
    await openList();
    await userEvent.click(screen.getByRole("option", { name: /alphabet/ }));

    await expect(args.onChange).toHaveBeenLastCalledWith("alphabet");
    await expect(editor).toHaveFocus();
  },
});

// Tab picks a suggestion only while the list is open: after Escape, it leaves the editor. The page
// doesn't hear of the keys that the list takes.
export const SuggestionKeys = meta.story({
  args: { extensions: words },
  render: function Render(args) {
    const [keys, setKeys] = useState<Array<string>>([]);
    return (
      // oxlint-disable-next-line jsx-a11y/no-static-element-interactions -- It stands for the page.
      <div onKeyDown={({ key }) => setKeys((all) => [...all, key])}>
        <StatefulCodeEditor {...args} />
        <output>{keys.filter((key) => key.length > 1).join(" ")}</output>
      </div>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.type(editor, "al");
    await openList();
    await userEvent.tab();
    await expect(args.onChange).toHaveBeenLastCalledWith("alpha");
    await expect(editor).toHaveFocus();

    await userEvent.keyboard("{Enter}be");
    await openList();
    await userEvent.keyboard("{Escape}");
    await expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    await expect(editor).toHaveFocus();
    await expect(canvas.getByRole("status")).toBeEmptyDOMElement();
    await userEvent.keyboard("{Escape}");
    await expect(canvas.getByRole("status")).toHaveTextContent(/^Escape$/);
    // With a selection too, which it collapses.
    await userEvent.keyboard("{Control>}a{/Control}{Escape}");
    await expect(canvas.getByRole("status")).toHaveTextContent(/^Escape Control Escape$/);

    await userEvent.tab();
    await expect(editor).not.toHaveFocus();
    await expect(args.onChange).toHaveBeenLastCalledWith("alpha\nbe");
  },
});

// CodeMirror takes no key for the list in the first moment after it opened: Tab must not leave the editor
// then. The clock stands still, so that the moment lasts.
export const TabRightAfterOpening = meta.story({
  args: { extensions: words },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const { now } = Date;
    const opened = now();
    // No spy: Storybook's reads the clock itself.
    Date.now = () => opened;
    try {
      await userEvent.type(editor, "al");
      await openList();
      await userEvent.tab();
    } finally {
      Date.now = now;
    }
    await expect(editor).toHaveFocus();
    await expect(args.onChange).toHaveBeenLastCalledWith("al");

    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await expect(args.onChange).toHaveBeenLastCalledWith("alpha");
  },
});

// Ctrl+/ comments the line of the caret out, and in again.
export const ToggleComment = meta.story({
  args: { extensions: words, value: "alpha" },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(await canvas.findByRole("textbox", { name: args.label }));
    await userEvent.keyboard("{Control>}/{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("// alpha");
    await userEvent.keyboard("{Control>}/{/Control}");
    await expect(args.onChange).toHaveBeenLastCalledWith("alpha");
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

// A text for people: long lines wrap, there are no line numbers, no bracket or quote closes by itself, and the
// browser checks the spelling.
export const Prose = meta.story({
  args: { mode: "prose", value: "A long sentence. ".repeat(30) },
  render: (args) => (
    <div style={{ inlineSize: "20rem" }}>
      <StatefulCodeEditor {...args} />
    </div>
  ),
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const { scrollWidth, clientWidth } = scroller(canvasElement);

    await expect(scrollWidth).toBe(clientWidth);
    await expect(canvasElement.querySelectorAll(".cm-line")).toHaveLength(1);
    await expect(canvasElement.querySelector(".cm-gutters")).not.toBeInTheDocument();
    await expect(editor).toHaveAttribute("spellcheck", "true");
    await expect(getComputedStyle(editor).fontFamily).toMatch(/mono/i);

    await userEvent.click(editor);
    await userEvent.keyboard('{Control>}a{/Control}([["');
    await expect(args.onChange).toHaveBeenLastCalledWith('(["');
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
  args: { value: policy, isReadOnly: true, extensions: words },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });

    await userEvent.tab();
    await expect(editor).toHaveFocus();
    await expect(editor).toHaveAttribute("aria-readonly", "true");
    await userEvent.keyboard("x{Enter}{Backspace}{Control>} {/Control}");
    await new Promise((resolve) => setTimeout(resolve, 200));
    await expect(screen.queryByRole("listbox")).not.toBeInTheDocument();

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

// A hint follows the data and the text, but is no part of it: neither the value, nor a copy, nor undo has
// it, and the caret passes it in one step.
export const Hints = meta.story({
  args: { value: "an ID, a UUID", extensions: abbreviations },
  render: function HintsStory(args) {
    const [data, setData] = useState(noMeanings);
    return (
      <>
        <StatefulCodeEditor {...args} data={data} />
        <Button
          onPress={() => {
            setData(someMeanings);
          }}
        >
          {text.replace}
        </Button>
      </>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect(codeEditorHintTexts(editor)).toEqual([]);
    await userEvent.click(canvas.getByRole("button", { name: text.replace }));
    await waitFor(() => expect(codeEditorHintTexts(editor)).toEqual(["identifier"]));
    await expect(args.onChange).not.toHaveBeenCalled();

    // From before the D, over the hint, to after the comma.
    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{Home}{/Control}".concat("{ArrowRight}".repeat(6), "ID "));
    await expect(args.onChange).toHaveBeenLastCalledWith("an ID,ID  a UUID");
    await expect(codeEditorHintTexts(editor)).toEqual(["identifier", "identifier"]);
    await userEvent.keyboard("{Control>}z{/Control}");
    await expect(codeEditorText(editor)).toBe("an ID, a UUID");
    await expect(codeEditorHintTexts(editor)).toEqual(["identifier"]);

    await userEvent.keyboard("{Control>}a{/Control}");
    const copied = await userEvent.copy();
    await expect(copied?.getData("text/plain")).toBe("an ID, a UUID");
  },
});

// A tooltip tells about the word under the pointer, also in a read-only editor. It stays on the screen, and
// hides once the pointer leaves the word.
export const HoverInfo = meta.story({
  args: {
    value: "tiny letters\n".repeat(4),
    extensions: wordLengths,
    isReadOnly: true,
    minLines: 12,
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await userEvent.pointer(codeEditorPointer(editor, "letters"));
    const tooltip = await screen.findByRole("tooltip");
    await expect(tooltip).toHaveTextContent(/^letters: /);

    await userEvent.pointer(codeEditorPointer(editor, "tiny"));
    await expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
    await new Promise((resolve) => setTimeout(resolve, 500));
    await expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    await userEvent.pointer(codeEditorPointer(editor, "letters"));
    await expect(await screen.findByRole("tooltip")).toBeVisible();
  },
});

// At the edges of the screen, the whole tooltip still shows, even for a word that starts before the visible
// part of a long line.
export const HoverInfoAtEdge = meta.story({
  args: { value: `${"x".repeat(200)} ${"y".repeat(10)}`, extensions: wordLengths },
  render: (args) => (
    <div style={{ inlineSize: "12rem", marginInlineStart: "auto" }}>
      <StatefulCodeEditor {...args} />
    </div>
  ),
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    const expectOnScreen = async () => {
      const tooltip = (await screen.findByRole("tooltip")).closest(".cm-tooltip");
      await waitFor(() => {
        const { left, right, top, bottom } = (tooltip as Element).getBoundingClientRect();
        const { clientWidth, clientHeight } = document.documentElement;
        return expect([left >= 0, right <= clientWidth, top >= 0, bottom <= clientHeight]).toEqual([
          true,
          true,
          true,
          true,
        ]);
      });
    };

    const scrolled = scroller(canvasElement);
    scrolled.scrollLeft = 400;
    await waitFor(() => expect(scrolled.scrollLeft).toBe(400));
    const { left, width } = scrolled.getBoundingClientRect();
    const { target, coords } = codeEditorPointer(editor, "xxx");
    await userEvent.pointer({ target, coords: { ...coords, clientX: left + width / 2 } });
    await expectOnScreen();

    // Another part of the text hides it, and the end of the line has its own.
    scrolled.scrollLeft = scrolled.scrollWidth;
    await userEvent.pointer(codeEditorPointer(editor, "yyyyyyyyyy"));
    await waitFor(() => expect(screen.getByRole("tooltip")).toHaveTextContent(/^y/));
    await expectOnScreen();
  },
});

// The underlines come once the user pauses, and the one of a word goes while they change it. F8 goes from
// one problem to the next, with its message, which a screen reader hears.
export const Problems = meta.story({
  args: { value: "a bad word, an odd one", extensions: spelling, minLines: 8 },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await expect(codeEditorProblemTexts(editor, "error")).toEqual([]);
    await waitForCheck(() => expect(codeEditorProblemTexts(editor, "error")).toEqual(["bad"]));
    await expect(codeEditorProblemTexts(editor, "warning")).toEqual(["odd"]);

    await userEvent.click(editor);
    await userEvent.keyboard("{Control>}{End}{/Control} bad");
    await expect(codeEditorProblemTexts(editor, "error")).toEqual(["bad"]);
    await waitForCheck(() =>
      expect(codeEditorProblemTexts(editor, "error")).toEqual(["bad", "bad"]),
    );
    await userEvent.keyboard("ly");
    await expect(codeEditorProblemTexts(editor, "error")).toEqual(["bad"]);

    const announced = canvasElement.querySelector(".cm-announced");
    await userEvent.keyboard("{Control>}{Home}{/Control}{F8}");
    await expect(await screen.findByText("The word is bad.")).toBeVisible();
    await waitFor(() =>
      expect(announced).toHaveTextContent(`${m.codeEditorError()}: The word is bad.`),
    );
    await userEvent.keyboard("{F8}");
    await expect(await screen.findByText("The word is odd.")).toBeVisible();
    await expect(screen.queryByText("The word is bad.")).not.toBeInTheDocument();
    await waitFor(() =>
      expect(announced).toHaveTextContent(`${m.codeEditorWarning()}: The word is odd.`),
    );
  },
});

export const HoveringProblem = meta.story({
  args: { value: "a word, a bad one", extensions: spelling, minLines: 8 },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitForCheck(() => expect(codeEditorProblemTexts(editor, "error")).toEqual(["bad"]));
    await userEvent.pointer(codeEditorPointer(editor, "bad"));

    await expect(await screen.findByText("The word is bad.")).toBeVisible();
    await expect(screen.getByText(m.codeEditorError())).toBeVisible();
  },
});

// Changed data changes the problems too, without a change of the text.
export const ProblemsFollowData = meta.story({
  args: { value: "an odd word", extensions: spelling },
  render: function ProblemsStory(args) {
    const [data, setData] = useState(nothingAllowed);
    return (
      <>
        <StatefulCodeEditor {...args} data={data} />
        <Button
          onPress={() => {
            setData(oddAllowed);
          }}
        >
          {text.replace}
        </Button>
      </>
    );
  },
  play: async ({ args, canvas, userEvent }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await waitForCheck(() => expect(codeEditorProblemTexts(editor, "warning")).toEqual(["odd"]));
    await userEvent.click(canvas.getByRole("button", { name: text.replace }));
    await waitForCheck(() => expect(codeEditorProblemTexts(editor, "warning")).toEqual([]));
  },
});

export const ReadOnlyWithoutProblems = meta.story({
  args: { value: "a bad word", extensions: spelling, isReadOnly: true },
  play: async ({ args, canvas }) => {
    const editor = await canvas.findByRole("textbox", { name: args.label });
    await new Promise((resolve) => setTimeout(resolve, 1200));
    await expect(codeEditorProblemTexts(editor, "error")).toEqual([]);
  },
});
