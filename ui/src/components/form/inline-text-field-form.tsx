import { useEffect, useRef } from "react";
import { z } from "zod/v4";

import { useAppForm } from "@/components/form/use-app-form.ts";

type InlineTextFieldFormProps = {
  // The field's value, as a collection holds it.
  value: string;
  // The rules of the value, such as a schema of a feature's <resource>-schema.ts.
  schema: z.ZodType<string, string>;
  label: string;
  // Saves the changed value, as a feature's useSave<Resource>Field does for one field.
  onSave: (value: string) => Promise<void>;
  placeholder?: string;
  // The value as plain text, without the edit mode, as for a field the actor may not update.
  isReadOnly?: boolean;
  variant?: "default" | "title";
};

// A field of a details page that the user edits in place, such as an identity's display name: the
// form's InlineTextField, in a form of its own that holds the value while the user edits it and
// checks it with schema.
export function InlineTextFieldForm({ value, schema, ...props }: InlineTextFieldFormProps) {
  const form = useAppForm({
    defaultValues: { value },
    validators: { onChange: z.object({ value: schema }) },
  });

  // The value changes, from the user's own save and its rollback, or from another tab or a list:
  // the form takes the latest value while the user isn't editing, and once the edit mode ends, so
  // that neither a rollback nor another change replaces what the user types.
  const editing = useRef(false);
  const latest = useRef(value);
  useEffect(() => {
    latest.current = value;
    if (!editing.current) {
      form.setFieldValue("value", value);
    }
  }, [form, value]);

  return (
    <form.AppField name="value">
      {(field) => (
        <field.InlineTextField
          {...props}
          onEditingChange={(isEditing) => {
            editing.current = isEditing;
            if (!isEditing) {
              form.setFieldValue("value", latest.current);
            }
          }}
        />
      )}
    </form.AppField>
  );
}
