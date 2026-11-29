import IconCalendar from "@tabler/icons-react/icons/IconCalendar";
import { Button as AriaButton } from "react-aria-components/Button";
import {
  DatePicker as AriaDatePicker,
  DateInput,
  DateSegment,
  Group,
} from "react-aria-components/DatePicker";
import { Dialog } from "react-aria-components/Dialog";

import { Calendar } from "@/components/ui/date-picker/calendar.tsx";
import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";
import { Popover } from "@/components/ui/popover";

import type { CalendarDate } from "@internationalized/date";
import type { Ref } from "react";
import type { DatePickerProps as AriaDatePickerProps } from "react-aria-components/DatePicker";

import styles from "@/components/ui/date-picker/date-picker.module.css";

// A day, without a time: the value is a CalendarDate of @internationalized/date. validationBehavior
// is always "aria": the browser's own validation never blocks a form, whose schema (zod) validates
// it instead.
type DatePickerProps = Omit<
  AriaDatePickerProps<CalendarDate>,
  "children" | "className" | "style" | "validationBehavior" | "validate" | "granularity"
> & {
  // The name of the field, above the box: a message.
  label: string;
  // A hint below the box.
  description?: string;
  // The error below the box, shown while isInvalid is set.
  errorMessage?: string;
  // For a parent that focuses the calendar's button.
  ref?: Ref<HTMLButtonElement>;
};

// A field that picks a day, of React Aria Components, which takes its props, such as value,
// onChange, minValue, maxValue and isDisabled: <DatePicker label={m.expiresAt()} minValue={…}
// value={…} onChange={…} />. The user types the day into its segments, in the order and the format
// of the locale, or picks it in the calendar that the button at its end opens; a day outside
// minValue and maxValue can't be picked there, and a typed one marks the field invalid. isInvalid
// with errorMessage shows the error below it. In a form of useAppForm, use the field's DatePicker
// (@/components/form), which binds it.
export function DatePicker({ label, description, errorMessage, ref, ...props }: DatePickerProps) {
  return (
    <AriaDatePicker
      {...props}
      granularity="day"
      validationBehavior="aria"
      className={`${fieldClassName} ${styles.datePicker}`}
    >
      <Label>{label}</Label>
      <Group className={styles.group}>
        <DateInput className={styles.input}>
          {(segment) => <DateSegment segment={segment} className={styles.segment} />}
        </DateInput>
        {/* React Aria names the button in the locale ("Calendar"). */}
        <AriaButton ref={ref} className={styles.button}>
          <IconCalendar aria-hidden className={styles.icon} />
        </AriaButton>
      </Group>
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
      <Popover placement="bottom end">
        <Dialog className={styles.dialog}>
          <Calendar />
        </Dialog>
      </Popover>
    </AriaDatePicker>
  );
}
