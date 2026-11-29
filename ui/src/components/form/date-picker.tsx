import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useFieldErrors } from "@/components/form/use-field-errors.ts";
import { DatePicker as UiDatePicker } from "@/components/ui/date-picker";

import type { CalendarDate } from "@internationalized/date";

type DatePickerProps = {
  label: string;
  description?: string;
  // The first and the last day that the user may pick; the form's schema still checks a typed day.
  minValue?: CalendarDate;
  maxValue?: CalendarDate;
};

// The DatePicker of the UI library, bound to a field of useAppForm that holds the picked day, as a
// CalendarDate of @internationalized/date, or null while there's none: render it with
// <form.AppField name="…">{(field) => <field.DatePicker label={m.…()} />}</form.AppField>.
// It shows the field's errors once the user has left the field, or the form has been submitted.
export function DatePicker(props: DatePickerProps) {
  const field = useFieldContext<CalendarDate | null>();
  const errors = useFieldErrors();

  return (
    <UiDatePicker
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
