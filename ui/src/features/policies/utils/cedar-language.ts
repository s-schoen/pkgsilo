import { LRLanguage } from "@codemirror/language";
import { styleTags, tags } from "@lezer/highlight";

import { parser } from "@/features/policies/utils/cedar.grammar";

// The language of a policy's source for CodeMirror: the parser of cedar.grammar, with a tag on each
// kind of token that has a color. Everything else, such as an operator or an attribute, has no tag.
export const cedarLanguage = LRLanguage.define({
  name: "cedar",
  parser: parser.configure({
    props: [
      styleTags({
        "permit forbid when unless in is has like if then else true false": tags.keyword,
        "principal action resource context": tags.variableName,
        String: tags.string,
        TypeName: tags.typeName,
        "LineComment BlockComment": tags.comment,
        // The whole name, so that a word in it, as in @if, is no keyword.
        "AnnotationName!": tags.annotation,
        // No color either, as an attribute's name.
        "RecordKey!": tags.propertyName,
      }),
    ],
  }),
  languageData: {
    commentTokens: { line: "//" },
    // Not ', which only a comment has. A closing one comes before a comma too.
    closeBrackets: { brackets: ["(", "[", "{", '"'], before: ")]}:;>," },
  },
});
