import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { Checkbox } from "@/components/ui/checkbox";
import { CheckboxGroup as UiCheckboxGroup } from "@/components/ui/checkbox-group";

type CheckboxGroupProps = {
  label: string;
  description?: string;
  // The options: a box for each, with its value and its text.
  items: ReadonlyArray<{ id: string; label: string }>;
  // Sets the field to the ids of the checked options itself, for a parent whose options exclude each
  // other. The one that the user has just checked is the last.
  onChange?: (checked: Array<string>) => void;
};

// The CheckboxGroup of the UI library, bound to a field of useAppForm that holds the ids of the
// checked options: render it with
// <form.AppField name="…">{(field) => <field.CheckboxGroup label={m.…()} items={…} />}</form.AppField>.
// It shows the field's errors once the user has left the group, or the form has been submitted.
export function CheckboxGroup({ label, description, items, onChange }: CheckboxGroupProps) {
  const field = useFieldContext<Array<string>>();
  const errors = useFieldErrors();

  return (
    <UiCheckboxGroup
      {...errors}
      label={label}
      description={description}
      name={field.name}
      value={field.state.value}
      onChange={onChange ?? field.handleChange}
      onBlur={() => {
        field.handleBlur();
      }}
    >
      {items.map((item) => (
        <Checkbox key={item.id} value={item.id}>
          {item.label}
        </Checkbox>
      ))}
    </UiCheckboxGroup>
  );
}
