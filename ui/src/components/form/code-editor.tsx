import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { CodeEditor as UiCodeEditor } from "@/components/ui/code-editor";

import type { ComponentProps } from "react";

type CodeEditorProps = Pick<
  ComponentProps<typeof UiCodeEditor>,
  | "label"
  | "isLabelHidden"
  | "description"
  | "extensions"
  | "data"
  | "minLines"
  | "maxLines"
  | "ref"
>;

// The CodeEditor of the UI library, bound to a string field of useAppForm. It isn't registered there,
// unlike the other fields: every page with a form, as the sign-in page, would load CodeMirror
// otherwise. So import it and render it with
// <form.AppField name="…">{() => <CodeEditor label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
export function CodeEditor(props: CodeEditorProps) {
  const field = useFieldContext<string>();
  const errors = useFieldErrors();

  return (
    <UiCodeEditor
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
