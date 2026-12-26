import IconMinus from "@tabler/icons-react/icons/IconMinus";
import IconPlus from "@tabler/icons-react/icons/IconPlus";
import { Button as AriaButton } from "react-aria-components/Button";
import { Group, Input, NumberField as AriaNumberField } from "react-aria-components/NumberField";

import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";

import type { Ref } from "react";
import type { NumberFieldProps as AriaNumberFieldProps } from "react-aria-components/NumberField";

import styles from "@/components/ui/number-field/number-field.module.css";

// validationBehavior is always "aria": the browser's own validation never blocks a form, whose
// schema (zod) validates it instead.
type NumberFieldProps = Omit<
  AriaNumberFieldProps,
  "children" | "className" | "style" | "validationBehavior" | "validate" | "isWheelDisabled"
> & {
  // The name of the field, above the box: a message.
  label: string;
  // A hint below the box.
  description?: string;
  // The error below the box, shown while isInvalid is set.
  errorMessage?: string;
  // For a parent that focuses the input.
  ref?: Ref<HTMLInputElement>;
};

// A field that takes a number, of React Aria Components, which takes its props, such as value,
// onChange, minValue, maxValue, step, formatOptions and isDisabled: <NumberField label={m.count()}
// minValue={0} step={1} formatOptions={{ maximumFractionDigits: 0 }} value={…} onChange={…} />. The
// user types the number, in the format of the locale, or steps it with the buttons at its end and
// the arrow keys. A typed number counts once the user leaves the field or presses Enter, which moves
// it into minValue and maxValue and onto a step; with minValue={0} it takes no minus, and without
// fraction digits no decimal separator. An empty field's value is NaN. The mouse wheel never changes
// the number, since scrolling past the field would. isInvalid with errorMessage shows the error
// below it. In a form of useAppForm, use the field's NumberField (@/components/form), which binds it.
export function NumberField({ label, description, errorMessage, ref, ...props }: NumberFieldProps) {
  return (
    <AriaNumberField
      {...props}
      isWheelDisabled
      validationBehavior="aria"
      className={fieldClassName}
    >
      <Label>{label}</Label>
      <Group className={styles.group}>
        <Input ref={ref} className={styles.input} />
        {/* React Aria names the buttons in the locale, with the label ("Decrease Count"). */}
        <AriaButton slot="decrement" className={styles.button}>
          <IconMinus aria-hidden className={styles.icon} />
        </AriaButton>
        <AriaButton slot="increment" className={styles.button}>
          <IconPlus aria-hidden className={styles.icon} />
        </AriaButton>
      </Group>
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
    </AriaNumberField>
  );
}
