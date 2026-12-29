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

// Where the pointer has to be to hover the first piece of a CodeEditor's text, or of a hint, that contains
// the text: a target for userEvent.pointer. The highlighting splits the text into pieces, such as a name
// and a string. CodeMirror finds what's hovered by the coordinates, which userEvent.hover leaves out.
export function codeEditorPointer(editor: HTMLElement, text: string) {
  const walker = document.createTreeWalker(editor, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode;
    const start = node.textContent?.indexOf(text) ?? -1;
    if (start !== -1 && node.parentElement) {
      const range = document.createRange();
      range.setStart(node, start);
      range.setEnd(node, start + text.length);
      const { left, top, width, height } = range.getBoundingClientRect();
      return {
        target: node.parentElement,
        coords: { clientX: left + width / 2, clientY: top + height / 2 },
      };
    }
  }
  throw new Error(`The editor doesn't show ${text}.`);
}

// The parts of a CodeEditor's text that are underlined for a problem of the severity, in their order.
export function codeEditorProblemTexts(editor: HTMLElement, severity: "error" | "warning") {
  return Array.from(
    editor.querySelectorAll(`.cm-lintRange-${severity}`),
    (range) => range.textContent,
  );
}

// How many lines a CodeEditor's box shows, without its padding, in a story: jsdom has no layout.
export function codeEditorVisibleLines(editor: HTMLElement) {
  const scroller = editor.closest(".cm-scroller");
  const line = editor.querySelector(".cm-line");
  if (!scroller || !line) {
    throw new Error("The editor has no lines yet.");
  }
  return Math.floor(scroller.clientHeight / line.getBoundingClientRect().height);
}
