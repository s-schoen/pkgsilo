import { indentService, syntaxHighlighting } from "@codemirror/language";
import { tagHighlighter, tags } from "@lezer/highlight";

import { cedarCompletions } from "@/features/policies/components/cedar-completions.ts";
import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";

import styles from "@/features/policies/components/cedar-extensions.module.css";

// Cedar for a CodeEditor, as its extensions: the language, its suggestions and its colors.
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
  // A new line starts below the text of the last one, as without a language. The grammar says nothing
  // about indentation, and CodeMirror would guess it from the brackets, wrongly inside a condition.
  indentService.of(() => null),
];
