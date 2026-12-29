// Before the first editor mounts: it lets CodeMirror's CSS past the Content-Security-Policy.
import "@/components/ui/code-editor/adopt-style-modules.ts";
import CodeMirror, {
  EditorState,
  EditorView,
  ExternalChange,
  Prec,
  Transaction,
  keymap,
} from "@uiw/react-codemirror";
import {
  useCallback,
  useEffect,
  useId,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { FieldErrorContext } from "react-aria-components/FieldError";
import { Group } from "react-aria-components/Group";
import { LabelContext } from "react-aria-components/Label";
import { Provider } from "react-aria-components/slots";
import { TextContext } from "react-aria-components/Text";

import { codeEditorCompletion } from "@/components/ui/code-editor/code-editor-completion.ts";
import { codeEditorTheme } from "@/components/ui/code-editor/code-editor-theme.ts";
import {
  Description,
  FieldError,
  Label,
  fieldClassName,
  fieldValidation,
} from "@/components/ui/field";
import { m } from "@/paraglide/messages.js";

import type { CodeEditorDataChange } from "@/components/ui/code-editor/code-editor-data.ts";
import type { BasicSetupOptions, Extension } from "@uiw/react-codemirror";
import type { CSSProperties, Ref } from "react";

import styles from "@/components/ui/code-editor/code-editor.module.css";

// What a parent can do with the editor through its ref.
export type CodeEditorHandle = {
  focus: () => void;
  // Adds the text at the end and puts the caret after it, as one step of undo. It changes nothing
  // before CodeMirror has created its view, right after the first render.
  append: (text: string) => void;
};

type CodeEditorProps = {
  // The name of the field, above the editor: a message.
  label: string;
  // Names the editor without showing the label, where the page shows its name already, as a
  // section's heading.
  isLabelHidden?: boolean;
  // A hint below the editor.
  description?: string;
  // The error below the editor, shown while isInvalid is set.
  errorMessage?: string;
  isInvalid?: boolean;
  // The keyboard still reaches and scrolls the text, which can be selected but not changed.
  isReadOnly?: boolean;
  // The text. The user's undo doesn't take back a change of it from outside the editor.
  value: string;
  onChange?: (value: string) => void;
  // What the text is. As prose, long lines wrap instead of scrolling, there are no line numbers, no
  // bracket or quote closes by itself or stands out, and the browser checks the spelling, corrects and
  // capitalizes, as in a text area.
  mode?: "code" | "prose";
  // When the editor loses the focus.
  onBlur?: () => void;
  // The extensions of CodeMirror that make up the language, such as its highlighting and its
  // suggestions. Pass a constant: the editor configures itself again for another array.
  extensions?: ReadonlyArray<Extension>;
  // What the extensions know from outside the text, made with the `of` of codeEditorData. Another one
  // changes the data without configuring the editor again. Keep an array for as long as its data.
  data?: CodeEditorDataChange | ReadonlyArray<CodeEditorDataChange>;
  // The height grows with the text from the fewest to the most lines, then the text scrolls. Without
  // maxLines, it shows every line.
  minLines?: number;
  maxLines?: number;
  // For a parent that focuses the editor or adds text to it.
  ref?: Ref<CodeEditorHandle>;
};

const noExtensions: ReadonlyArray<Extension> = [];

// Line numbers, matching and closing brackets, and undo and redo, with the keys of an editor. The wrapper turns
// everything on that isn't named here.
const basicSetup: BasicSetupOptions = {
  lineNumbers: true,
  bracketMatching: true,
  history: true,
  historyKeymap: true,
  defaultKeymap: true,
  allowMultipleSelections: false,
  // The pairs are those of the language, in the closeBrackets of its data.
  closeBrackets: true,
  closeBracketsKeymap: true,
  // code-editor-completion.ts brings both.
  autocompletion: false,
  completionKeymap: false,
  crosshairCursor: false,
  // The browser draws the selection and the caret.
  drawSelection: false,
  dropCursor: false,
  foldGutter: false,
  foldKeymap: false,
  highlightActiveLine: false,
  highlightActiveLineGutter: false,
  highlightSelectionMatches: false,
  highlightSpecialChars: false,
  indentOnInput: false,
  lintKeymap: false,
  rectangularSelection: false,
  searchKeymap: false,
  // Its colors are fixed: a language brings its own, from the tokens.
  syntaxHighlighting: false,
};

const proseSetup: BasicSetupOptions = {
  ...basicSetup,
  lineNumbers: false,
  bracketMatching: false,
  closeBrackets: false,
  closeBracketsKeymap: false,
};

const proseExtensions: ReadonlyArray<Extension> = [
  EditorView.lineWrapping,
  // CodeMirror turns these off by itself.
  EditorView.contentAttributes.of({
    spellcheck: "true",
    autocorrect: "on",
    autocapitalize: "sentences",
    writingsuggestions: "true",
  }),
];

// CodeMirror's Escape collapses a selection and keeps the key from the page, so that a dialog around the
// editor would close only on the second Escape. This collapses it first and passes the key on, as every
// field does. An open list of suggestions still takes the key before it.
const escapeForPage = Prec.high(
  keymap.of([
    {
      key: "Escape",
      run: (view) => {
        const { empty, head } = view.state.selection.main;
        if (!empty) {
          view.dispatch({ selection: { anchor: head } });
        }
        return false;
      },
    },
  ]),
);

// Corrects how the wrapper sets a value that differs from the text, which it does with a transaction
// marked as ExternalChange.
//
// While the user types, the wrapper waits: 200 ms after the last key, it sets the value that it
// couldn't before. That is an outdated one if the user pressed a key between a render and its
// effects, and would remove what they typed since. So only the current value gets through.
//
// The change isn't the user's, so it stays out of the history: undo would bring back a text that
// someone else has replaced since, such as a policy's source from before a refetch.
function outsideChanges(initialValue: string) {
  let currentValue = initialValue;
  return {
    setCurrentValue: (value: string) => {
      currentValue = value;
    },
    extension: EditorState.transactionFilter.of((transaction) => {
      if (!transaction.annotation(ExternalChange)) {
        return transaction;
      }
      // As CodeMirror's text, which has no \r\n.
      if (!transaction.newDoc.eq(transaction.startState.toText(currentValue))) {
        return [];
      }
      return [transaction, { annotations: Transaction.addToHistory.of(false) }];
    }),
  };
}

// An editor for code, such as a policy's source, with the label, the description and the error of a
// field: CodeMirror, with line numbers and the language that its extensions bring:
// <CodeEditor label={m.policySource()} extensions={cedar} value={…} onChange={…} />.
// Tab moves the focus on, and Escape reaches the page, as in every field, unless the list of the
// language's suggestions is open, and long lines scroll. The browser doesn't check the
// spelling of the text, or correct it: CodeMirror turns that off by itself. mode="prose" suits a text
// for people instead, as Markdown. In a form of useAppForm,
// use the CodeEditor of @/components/form/code-editor.tsx, which binds it to the field.
//
// The editor is no input but an element with the role textbox, so React Aria's TextField can't wrap
// it: it provides the label, the description and the error with the contexts that a TextField
// provides, and links them to the element itself.
export function CodeEditor({
  label,
  isLabelHidden = false,
  description,
  errorMessage,
  isInvalid = false,
  isReadOnly = false,
  value,
  onChange,
  mode = "code",
  onBlur,
  extensions = noExtensions,
  data,
  minLines = 4,
  maxLines,
  ref,
}: CodeEditorProps) {
  const id = useId();
  const labelId = `${id}-label`;
  const descriptionId = `${id}-description`;
  const errorId = `${id}-error`;

  const view = useRef<EditorView>(null);
  // CodeMirror's view comes after the first render, so an effect of the parent may focus it too early.
  const focusOnceCreated = useRef(false);
  const focus = useCallback(() => {
    if (view.current) {
      view.current.focus();
    } else {
      focusOnceCreated.current = true;
    }
  }, []);
  const append = useCallback((text: string) => {
    const created = view.current;
    if (!created) {
      return;
    }
    const end = created.state.doc.length;
    created.dispatch({
      changes: { from: end, insert: text },
      selection: { anchor: end + text.length },
      scrollIntoView: true,
      // Undo joins what the user types, but not this, with the typing right before it.
      userEvent: "input",
    });
  }, []);
  useImperativeHandle(ref, () => ({ focus, append }), [focus, append]);

  const [outside] = useState(() => outsideChanges(value));
  // A layout effect, so that it runs before the wrapper's own effect, which sets the value.
  useLayoutEffect(() => {
    outside.setCurrentValue(value);
  }, [outside, value]);

  useEffect(() => {
    if (data) {
      view.current?.dispatch({ effects: data });
    }
  }, [data]);

  const describedBy = [description && descriptionId, isInvalid && errorId]
    .filter(Boolean)
    .join(" ");
  const selectionDeleted = m.codeEditorSelectionDeleted();
  const completions = m.codeEditorCompletions();
  const allExtensions = useMemo(
    () => [
      codeEditorTheme,
      escapeForPage,
      outside.extension,
      EditorView.contentAttributes.of({
        // The element takes the focus without it, but axe doesn't know that: it would report a text
        // that scrolls as out of the keyboard's reach.
        tabindex: "0",
        ...(isLabelHidden ? { "aria-label": label } : { "aria-labelledby": labelId }),
        ...(describedBy ? { "aria-describedby": describedBy } : {}),
        ...(isInvalid ? { "aria-invalid": "true" } : {}),
      }),
      // What CodeMirror tells a screen reader: an announcement, and the name of the list.
      EditorState.phrases.of({ "Selection deleted": selectionDeleted, Completions: completions }),
      ...(mode === "prose" ? proseExtensions : []),
      ...(isReadOnly ? [] : codeEditorCompletion),
      ...extensions,
    ],
    [
      outside,
      isLabelHidden,
      label,
      labelId,
      describedBy,
      isInvalid,
      isReadOnly,
      mode,
      selectionDeleted,
      completions,
      extensions,
    ],
  );

  return (
    <Provider
      values={[
        // A <label> focuses only an input, so the label is a <span> that focuses the editor itself.
        [LabelContext, { id: labelId, elementType: "span", onClick: focus }],
        [
          TextContext,
          { slots: { description: { id: descriptionId }, errorMessage: { id: errorId } } },
        ],
        [FieldErrorContext, fieldValidation(isInvalid, errorMessage)],
      ]}
    >
      <div className={fieldClassName}>
        {!isLabelHidden && <Label>{label}</Label>}
        <Group
          role="presentation"
          isInvalid={isInvalid}
          className={styles.group}
          style={
            {
              "--code-editor-min-lines": minLines,
              "--code-editor-max-lines": maxLines,
            } as CSSProperties
          }
        >
          <CodeMirror
            className={styles.editor}
            theme="none"
            basicSetup={mode === "prose" ? proseSetup : basicSetup}
            indentWithTab={false}
            extensions={allExtensions}
            value={value}
            onChange={onChange}
            readOnly={isReadOnly}
            onBlur={onBlur}
            onCreateEditor={(created) => {
              view.current = created;
              if (data) {
                created.dispatch({ effects: data });
              }
              if (focusOnceCreated.current) {
                focusOnceCreated.current = false;
                created.focus();
              }
            }}
          />
        </Group>
        {description && <Description>{description}</Description>}
        <FieldError>{errorMessage}</FieldError>
      </div>
    </Provider>
  );
}
