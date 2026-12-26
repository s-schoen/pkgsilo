import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { NumberField as UiNumberField } from "@/components/ui/number-field";

type NumberFieldProps = {
  label: string;
  description?: string;
  // The smallest and the largest number, which a typed one moves into.
  minValue?: number;
  maxValue?: number;
  // The distance between two numbers, which a typed one moves onto.
  step?: number;
  // The format of the number, which also decides what the user can type.
  formatOptions?: Intl.NumberFormatOptions;
};

// The NumberField of the UI library, bound to a field of useAppForm that holds the number, or null
// while the field is empty: render it with
// <form.AppField name="…">{(field) => <field.NumberField label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
export function NumberField(props: NumberFieldProps) {
  const field = useFieldContext<number | null>();
  const errors = useFieldErrors();

  return (
    <UiNumberField
      {...props}
      {...errors}
      name={field.name}
      value={field.state.value ?? Number.NaN}
      onChange={(value) => {
        field.handleChange(Number.isNaN(value) ? null : value);
      }}
      onBlur={() => {
        field.handleBlur();
      }}
    />
  );
}
