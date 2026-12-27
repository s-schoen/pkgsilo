// The text that a CodeEditor shows, from its element with the role textbox, which is no input:
// toHaveValue doesn't work on it. It leaves out the hints, which are no part of the text. A long text is
// incomplete, since CodeMirror renders only the lines near the visible ones.
export function codeEditorText(editor: HTMLElement) {
  return Array.from(editor.querySelectorAll(".cm-line"), (line) => {
    const text = line.cloneNode(true) as Element;
    for (const hint of text.querySelectorAll(".cm-hint")) {
      hint.remove();
    }
    return text.textContent;
  }).join("\n");
}

// The hints that a CodeEditor shows in its text, in their order.
export function codeEditorHintTexts(editor: HTMLElement) {
  return Array.from(editor.querySelectorAll(".cm-hint"), (hint) => hint.textContent);
}
