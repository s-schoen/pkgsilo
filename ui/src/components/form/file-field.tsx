import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { FileField as UiFileField } from "@/components/ui/file-field";

type FileFieldProps = {
  label: string;
  description?: string;
  acceptedFileTypes?: ReadonlyArray<string>;
  isDisabled?: boolean;
};

// The FileField of the UI library, bound to a field of useAppForm that holds the chosen File, or
// null while there's none: render it with
// <form.AppField name="…">{(field) => <field.FileField label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the button, or the form has been submitted.
export function FileField(props: FileFieldProps) {
  const field = useFieldContext<File | null>();
  const errors = useFieldErrors();

  return (
    <UiFileField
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
