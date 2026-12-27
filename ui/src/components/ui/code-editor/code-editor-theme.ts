import { EditorView } from "@uiw/react-codemirror";

// The height of a number of lines, with the padding above and below them. The number is a custom
// property that CodeEditor sets, so that one theme serves every editor: CodeMirror never removes the
// CSS of a theme.
function linesHeight(property: string) {
  return `calc(var(${property}) * var(--font-size-sm) * var(--line-height-normal) + 2 * var(--space-2))`;
}

const minHeight = linesHeight("--code-editor-min-lines");

// The look of what's inside the editor's box, which code-editor.module.css styles: as TextArea, in
// the monospace font. The styles are a theme and not in the CSS module, since CodeMirror's own
// stylesheet comes after the UI's and would win. Each selector is as specific as the rule of
// CodeMirror that it replaces.
export const codeEditorTheme = EditorView.theme({
  "&": {
    // Without --code-editor-max-lines, the value is invalid, and so none: the editor shows every line.
    maxHeight: linesHeight("--code-editor-max-lines"),
    fontSize: "var(--font-size-sm)",
    background: "inherit",
  },
  // The box shows the focus.
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": {
    fontFamily: "var(--font-mono)",
    lineHeight: "var(--line-height-normal)",
    background: "inherit",
  },
  // The fewest lines are the height of the content, not of the editor, so that a click below the last
  // line focuses it.
  ".cm-content": {
    minHeight,
    paddingBlock: "var(--space-2)",
    caretColor: "var(--color-accent)",
  },
  ".cm-line": { paddingInline: "var(--space-2) var(--space-3)" },
  // The line numbers stay in place while a long line scrolls below them, so they need the box's fill.
  ".cm-gutters": {
    color: "var(--color-text-tertiary)",
    background: "inherit",
  },
  ".cm-gutters.cm-gutters-before": { border: "none" },
  ".cm-gutter": { minHeight },
  ".cm-lineNumbers .cm-gutterElement": {
    minWidth: "var(--space-6)",
    paddingInline: "var(--space-2)",
  },
  "&.cm-focused .cm-matchingBracket": { background: "var(--color-accent-subtle-pressed)" },
  "&.cm-focused .cm-nonmatchingBracket": { background: "var(--color-danger-subtle-pressed)" },
});
