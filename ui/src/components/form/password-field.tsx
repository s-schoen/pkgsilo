import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { PasswordField as UiPasswordField } from "@/components/ui/password-field";

type PasswordFieldProps = {
  label: string;
  description?: string;
  // What the browser and a password manager may fill in: "current-password" for the password that
  // the user has, "new-password" for one that it chooses.
  autoComplete?: "current-password" | "new-password";
};

// The PasswordField of the UI library, bound to a string field of useAppForm: render it with
// <form.AppField name="…">{(field) => <field.PasswordField label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
export function PasswordField(props: PasswordFieldProps) {
  const field = useFieldContext<string>();
  const errors = useFieldErrors();

  return (
    <UiPasswordField
      {...props}
      {...errors}
      name={field.name}
      value={field.state.value}
      onChange={field.handleChange}
      onBlur={() => {
        field.handleBlur();
      }}
    />
  );
}
