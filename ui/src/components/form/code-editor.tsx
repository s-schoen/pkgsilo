import { Suspense, lazy } from "react";

import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";

import type { CodeEditor as UiCodeEditorType } from "@/components/ui/code-editor";
import type { ComponentProps } from "react";

// Loaded once a form shows it: use-app-form.ts imports every field component, and so every page with
// a form, as the sign-in page, would load CodeMirror otherwise.
const UiCodeEditor = lazy(async () => {
  const { CodeEditor: component } = await import("@/components/ui/code-editor");
  return { default: component };
});

type CodeEditorProps = Pick<
  ComponentProps<typeof UiCodeEditorType>,
  "label" | "isLabelHidden" | "description" | "extensions" | "minLines" | "maxLines" | "ref"
>;

// The CodeEditor of the UI library, bound to a string field of useAppForm: render it with
// <form.AppField name="…">{(field) => <field.CodeEditor label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
// The field shows once the editor's code has loaded, and only then sets its ref.
export function CodeEditor(props: CodeEditorProps) {
  const field = useFieldContext<string>();
  const errors = useFieldErrors();

  return (
    <Suspense>
      <UiCodeEditor
        {...props}
        {...errors}
        value={field.state.value}
        onChange={field.handleChange}
        onBlur={() => {
          field.handleBlur();
        }}
      />
    </Suspense>
  );
}
