import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { MarkdownEditor as SharedMarkdownEditor } from "@/components/markdown/markdown-editor.tsx";

import type { ComponentProps } from "react";

type MarkdownEditorProps = Pick<
  ComponentProps<typeof SharedMarkdownEditor>,
  "label" | "isLabelHidden" | "minLines" | "maxLines" | "ref"
>;

// The MarkdownEditor, bound to a string field of useAppForm. Like CodeEditor (code-editor.tsx), it isn't
// registered there, so that only the pages that show it load CodeMirror: import it and render it with
// <form.AppField name="…">{() => <MarkdownEditor label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
export function MarkdownEditor(props: MarkdownEditorProps) {
  const field = useFieldContext<string>();
  const errors = useFieldErrors();

  return (
    <SharedMarkdownEditor
      {...props}
      {...errors}
      value={field.state.value}
      onChange={field.handleChange}
      onBlur={() => {
        field.handleBlur();
      }}
    />
  );
}
