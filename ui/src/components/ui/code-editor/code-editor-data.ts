import { StateEffect, StateField } from "@uiw/react-codemirror";

import type { EditorState, Extension } from "@uiw/react-codemirror";

// The change of a language's data, for the prop `data` of CodeEditor.
export type CodeEditorDataChange = StateEffect<unknown>;

export type CodeEditorData<Value> = {
  // Belongs to the language's extensions.
  extension: Extension;
  // Sets the data. Keep it for as long as the value stays the same.
  of: (value: Value) => CodeEditorDataChange;
  read: (state: EditorState) => Value;
};

// Data from outside the text that a language needs, such as the names of objects. It may change while the
// editor is open, which the extensions, a constant, can't. Call it once per kind of data, in a module.
export function codeEditorData<Value>(initial: Value): CodeEditorData<Value> {
  const change = StateEffect.define<Value>();
  const field = StateField.define<Value>({
    create: () => initial,
    update: (value, { effects }) => effects.findLast((effect) => effect.is(change))?.value ?? value,
  });
  return {
    extension: field,
    of: (value) => change.of(value),
    read: (state) => state.field(field),
  };
}
