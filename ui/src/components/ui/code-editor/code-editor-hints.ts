import { Decoration, ViewPlugin, WidgetType } from "@uiw/react-codemirror";

import type {
  DecorationSet,
  EditorState,
  EditorView,
  Extension,
  ViewUpdate,
} from "@uiw/react-codemirror";

// A text that the editor shows at a position without it being part of the source.
export type CodeEditorHint = { position: number; text: string };

// Shows the hints that a language finds, in the order of their positions. They follow the text, the syntax
// tree and the data of codeEditorData. code-editor-theme.ts styles them.
//
// They're no part of the text, so copying, undo and the value leave them out. A screen reader does read
// them, since a hint explains what's before it.
export function codeEditorHints(
  find: (state: EditorState) => ReadonlyArray<CodeEditorHint>,
): Extension {
  const decorate = ({ state }: EditorView) =>
    Decoration.set(
      find(state).map(({ position, text }) =>
        // Before the caret at the same position, so that what's typed there doesn't jump over it.
        Decoration.widget({ widget: new HintWidget(text), side: -1 }).range(position),
      ),
    );

  return ViewPlugin.fromClass(
    class {
      hints: DecorationSet;

      constructor(view: EditorView) {
        this.hints = decorate(view);
      }

      update({ docChanged, transactions, view }: ViewUpdate) {
        // Changed data comes as an effect, and so does the tree once the parser has got further.
        if (docChanged || transactions.some(({ effects }) => effects.length > 0)) {
          this.hints = decorate(view);
        }
      }
    },
    { decorations: ({ hints }) => hints },
  );
}

class HintWidget extends WidgetType {
  readonly text: string;

  constructor(text: string) {
    super();
    this.text = text;
  }

  override eq(other: HintWidget) {
    return other.text === this.text;
  }

  override toDOM() {
    const hint = document.createElement("span");
    hint.className = "cm-hint";
    hint.textContent = this.text;
    return hint;
  }

  // A click on it puts the caret there, as one on the text does.
  override ignoreEvent() {
    return false;
  }
}
