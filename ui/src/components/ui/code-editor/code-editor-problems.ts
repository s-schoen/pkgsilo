import { forEachDiagnostic, linter, nextDiagnostic, setDiagnosticsEffect } from "@codemirror/lint";
import { EditorState, EditorView, keymap } from "@uiw/react-codemirror";

import { m } from "@/paraglide/messages.js";

import type { CodeEditorData } from "@/components/ui/code-editor/code-editor-data.ts";
import type { Diagnostic } from "@codemirror/lint";
import type { Extension } from "@uiw/react-codemirror";

// A problem in a part of the text. The part shouldn't be empty: there would be nothing to underline.
export type CodeEditorProblem = {
  from: number;
  to: number;
  severity: "error" | "warning";
  message: string;
};

// Underlines the problems that a language finds, once the user has paused for a moment, and again when one
// of the kinds of data changes that the function reads. The message shows on hover, and F8 goes to the next
// problem and shows and announces its message. A read-only editor has none, and a form can still be
// submitted. What takes a promise, which mustn't reject, belongs in a call of its own, so that the other
// problems don't wait for it. code-editor-theme.ts styles it all.
export function codeEditorProblems(
  find: (
    state: EditorState,
  ) => ReadonlyArray<CodeEditorProblem> | Promise<ReadonlyArray<CodeEditorProblem>>,
  data: ReadonlyArray<Pick<CodeEditorData<unknown>, "read">> = [],
): Extension {
  return [
    linter(async ({ state }) => (state.readOnly ? [] : (await find(state)).map(diagnostic)), {
      needsRefresh: ({ startState, state }) =>
        startState.readOnly !== state.readOnly ||
        data.some(({ read }) => read(startState) !== read(state)),
    }),
    outdatedProblems,
    problemKeys,
  ];
}

// The message says which of the two it is, so that nothing depends on the look of the underline.
function diagnostic({ from, to, severity, message }: CodeEditorProblem): Diagnostic {
  const label = severity === "error" ? m.codeEditorError() : m.codeEditorWarning();
  return {
    from,
    to,
    severity,
    message: `${label}: ${message}`,
    renderMessage: () => {
      const content = document.createElement("div");
      const strong = document.createElement("strong");
      strong.textContent = label;
      const text = document.createElement("div");
      text.textContent = message;
      content.append(strong, text);
      return content;
    },
  };
}

// CodeMirror keeps an underline until the next check. What the user is changing may be right already, so
// its underline goes at once.
const outdatedProblems = EditorState.transactionExtender.of((transaction) => {
  if (!transaction.docChanged) {
    return null;
  }
  const kept: Array<Diagnostic> = [];
  let count = 0;
  forEachDiagnostic(transaction.startState, (found, from, to) => {
    const { changes } = transaction;
    count += 1;
    if (changes.touchesRange(from, to) === false) {
      kept.push({ ...found, from: changes.mapPos(from, 1), to: changes.mapPos(to, -1) });
    }
  });
  return kept.length < count ? { effects: setDiagnosticsEffect.of(kept) } : null;
});

// Only F8: the other key of lintKeymap opens a panel.
const problemKeys = keymap.of([{ key: "F8", run: goToNextProblem }]);

function goToNextProblem(view: EditorView): boolean {
  if (!nextDiagnostic(view)) {
    return false;
  }
  const { from, to } = view.state.selection.main;
  const messages: Array<string> = [];
  forEachDiagnostic(view.state, ({ message }, start, end) => {
    if (start <= from && to <= end) {
      messages.push(message);
    }
  });
  // The focus stays in the text, where a screen reader reads only what's selected.
  view.dispatch({ effects: EditorView.announce.of(messages.join(" ")) });
  return true;
}
