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
    borderRadius: "inherit",
  },
  // The box shows the focus.
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": {
    fontFamily: "var(--font-mono)",
    lineHeight: "var(--line-height-normal)",
    background: "inherit",
    borderRadius: "inherit",
  },
  // The fewest lines are the height of the content, not of the editor, so that a click below the last
  // line focuses it.
  ".cm-content": {
    minHeight,
    paddingBlock: "var(--space-2)",
    caretColor: "var(--color-accent)",
  },
  ".cm-line": { paddingInline: "var(--space-2) var(--space-3)" },
  // Without line numbers, the text is as far from both edges, as in TextArea.
  ".cm-lineWrapping .cm-line": { paddingInline: "var(--space-3)" },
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
  // A hint in the text, dimmed and in the font of the page, which tells it from the source.
  ".cm-hint": {
    marginInline: "var(--space-1)",
    fontFamily: "var(--font-sans)",
    fontSize: "var(--font-size-xs)",
    color: "var(--color-text-tertiary)",
  },
  // The list of suggestions and the info beside it, as the library's popover.
  "& .cm-tooltip": {
    padding: "var(--space-1)",
    fontFamily: "var(--font-sans)",
    fontSize: "var(--font-size-sm)",
    color: "var(--color-text)",
    background: "var(--color-surface-1)",
    border: "var(--border-width) solid var(--color-border-subtle)",
    borderRadius: "var(--radius-lg)",
    boxShadow: "var(--shadow-overlay)",
  },
  ".cm-tooltip.cm-completionInfo": {
    padding: "var(--space-2) var(--space-3)",
    marginInline: "var(--space-1)",
    whiteSpace: "normal",
  },
  // What the pointer rests on. It scrolls where the screen has too little room for it.
  ".cm-tooltip.cm-tooltip-hover": {
    maxWidth: "min(var(--size-popup-max), 100vw)",
    padding: "0",
    overflow: "auto",
  },
  ".cm-tooltip-hover .cm-tooltip-section": { padding: "var(--space-2) var(--space-3)" },
  "& .cm-tooltip-section:not(:first-child)": {
    borderTop: "var(--border-width) solid var(--color-border-subtle)",
  },
  // The underlines of the problems: wavy for an error, dotted for a warning. CodeMirror's own are images,
  // whose colors can't be tokens.
  ".cm-lintRange": {
    paddingBottom: "0",
    backgroundImage: "none",
    textDecorationLine: "underline",
    textDecorationThickness: "from-font",
    textDecorationSkipInk: "none",
    textUnderlineOffset: "0.2em",
  },
  ".cm-lintRange-error": {
    textDecorationStyle: "wavy",
    textDecorationColor: "var(--color-border-danger)",
  },
  ".cm-lintRange-warning": {
    textDecorationStyle: "dotted",
    textDecorationThickness: "2px",
    textDecorationColor: "var(--color-text-warning)",
  },
  // Their messages. The section around them has the padding.
  ".cm-tooltip-lint": { listStyle: "none" },
  ".cm-diagnostic": { padding: "0", marginLeft: "0", border: "none" },
  ".cm-diagnostic + .cm-diagnostic": { marginTop: "var(--space-2)" },
  ".cm-diagnostic-error strong": { color: "var(--color-text-danger)" },
  ".cm-diagnostic-warning strong": { color: "var(--color-text-warning)" },
  // The rows, as those of the library's list box.
  ".cm-tooltip.cm-tooltip-autocomplete > ul": {
    minWidth: "var(--size-popup-min)",
    maxWidth: "var(--size-popup-max)",
    maxHeight: "calc(8 * var(--control-height-lg))",
    fontFamily: "inherit",
  },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li": {
    display: "flex",
    gap: "var(--control-gap-md)",
    alignItems: "center",
    minHeight: "var(--control-height-lg)",
    padding: "var(--space-1) var(--space-2)",
    lineHeight: "var(--line-height-tight)",
    cursor: "default",
    borderRadius: "var(--radius-md)",
  },
  ".cm-tooltip-autocomplete ul li[aria-selected]": {
    color: "inherit",
    background: "var(--color-layer-transparent-hovered)",
  },
  ".cm-tooltip-autocomplete-disabled ul li[aria-selected]": {
    background: "var(--color-layer-transparent-hovered)",
  },
  ".cm-completionLabel": { overflow: "hidden", textOverflow: "ellipsis" },
  ".cm-completionMatchedText": {
    fontWeight: "var(--font-weight-semibold)",
    textDecoration: "none",
  },
  ".cm-completionDetail": {
    marginLeft: "0",
    fontSize: "var(--font-size-xs)",
    fontStyle: "normal",
    color: "var(--color-text-tertiary)",
  },
});
