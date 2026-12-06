import { CheckboxGroup as AriaCheckboxGroup } from "react-aria-components/CheckboxGroup";

import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";

import type { ReactNode } from "react";
import type { CheckboxGroupProps as AriaCheckboxGroupProps } from "react-aria-components/CheckboxGroup";

import styles from "@/components/ui/checkbox-group/checkbox-group.module.css";

// validationBehavior is always "aria": the browser's own validation never blocks a form, whose
// schema (zod) validates it instead.
type CheckboxGroupProps = Omit<
  AriaCheckboxGroupProps,
  "children" | "className" | "style" | "validationBehavior" | "validate"
> & {
  // The name of the group, above the boxes: a message.
  label: string;
  // A hint below the boxes.
  description?: string;
  // The error below the boxes, shown while isInvalid is set.
  errorMessage?: string;
  // The boxes: a Checkbox (@/components/ui/checkbox) for each option, whose value is the option's.
  children: ReactNode;
};

// Any number of a few options, checked in a list of boxes, of React Aria Components, which takes
// its props, such as value, onChange and isDisabled, and holds the values of the checked boxes:
// <CheckboxGroup label={m.distributions()} value={…} onChange={…}>
//   <Checkbox value="stable">stable</Checkbox>
// </CheckboxGroup>.
// In a form of useAppForm, use the field's CheckboxGroup (@/components/form), which binds it.
export function CheckboxGroup({
  label,
  description,
  errorMessage,
  children,
  ...props
}: CheckboxGroupProps) {
  return (
    <AriaCheckboxGroup {...props} validationBehavior="aria" className={fieldClassName}>
      <Label>{label}</Label>
      <div className={styles.options}>{children}</div>
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
    </AriaCheckboxGroup>
  );
}
