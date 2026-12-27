// The text that a CodeEditor shows, from its element with the role textbox, which is no input:
// toHaveValue doesn't work on it. A long text is incomplete, since CodeMirror renders only the lines
// near the visible ones.
export function codeEditorText(editor: HTMLElement) {
  return Array.from(editor.querySelectorAll(".cm-line"), (line) => line.textContent).join("\n");
}
