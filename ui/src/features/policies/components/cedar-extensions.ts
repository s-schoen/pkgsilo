import {
  ensureSyntaxTree,
  indentService,
  syntaxHighlighting,
  syntaxTree,
} from "@codemirror/language";
import { tagHighlighter, tags } from "@lezer/highlight";

import { codeEditorHints, codeEditorHover, codeEditorProblems } from "@/components/ui/code-editor";
import {
  cedarCompletions,
  cedarLateCompletions,
} from "@/features/policies/components/cedar-completions.ts";
import { cedarHover } from "@/features/policies/components/cedar-hover.ts";
import {
  cedarDistributionsData,
  cedarObjectsData,
} from "@/features/policies/components/cedar-objects-data.ts";
import {
  cedarDistributionProblems,
  cedarProblems,
} from "@/features/policies/utils/cedar-checks.ts";
import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import { cedarNameHints } from "@/features/policies/utils/cedar-objects.ts";

import styles from "@/features/policies/components/cedar-extensions.module.css";

// The most milliseconds that the parser takes for a check. A source that the server accepts is far smaller
// than what it parses until then.
const parseTimeout = 200;

// Cedar for a CodeEditor, as its extensions: the language, its suggestions, its colors, its tooltips, its
// checks and the names of the objects, which useCedarObjects loads: use useCedarEditor, which brings both.
export const cedarExtensions = [
  cedarLanguage,
  cedarLanguage.data.of({ autocomplete: cedarCompletions }),
  syntaxHighlighting(
    tagHighlighter([
      { tag: tags.keyword, class: styles.keyword },
      { tag: tags.string, class: styles.string },
      { tag: tags.typeName, class: styles.type },
      { tag: tags.comment, class: styles.comment },
      { tag: tags.variableName, class: styles.variable },
    ]),
  ),
  cedarObjectsData.extension,
  cedarDistributionsData.extension,
  cedarLateCompletions,
  codeEditorHints((state) =>
    cedarNameHints(syntaxTree(state), state.doc.toString(), cedarObjectsData.read(state)),
  ),
  codeEditorHover(cedarHover),
  codeEditorProblems(
    (state) => {
      const tree = ensureSyntaxTree(state, state.doc.length, parseTimeout);
      return tree ? cedarProblems(tree, state.doc.toString(), cedarObjectsData.read(state)) : [];
    },
    [cedarObjectsData],
  ),
  // On its own, since it may have to load the distributions first.
  codeEditorProblems(
    (state) => {
      const tree = ensureSyntaxTree(state, state.doc.length, parseTimeout);
      return tree
        ? cedarDistributionProblems(tree, state.doc.toString(), cedarDistributionsData.read(state))
        : [];
    },
    [cedarDistributionsData],
  ),
  // A new line starts below the text of the last one, as without a language. The grammar says nothing
  // about indentation, and CodeMirror would guess it from the brackets, wrongly inside a condition.
  indentService.of(() => null),
];
