import IconEye from "@tabler/icons-react/icons/IconEye";
import IconEyeOff from "@tabler/icons-react/icons/IconEyeOff";
import { useState } from "react";
import { Group } from "react-aria-components/Group";
import { Input } from "react-aria-components/Input";
import { TextField as AriaTextField } from "react-aria-components/TextField";
import { ToggleButton } from "react-aria-components/ToggleButton";

import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";
import { m } from "@/paraglide/messages.js";

import type { Ref } from "react";
import type { TextFieldProps as AriaTextFieldProps } from "react-aria-components/TextField";

import styles from "@/components/ui/password-field/password-field.module.css";

// validationBehavior is always "aria": the browser's own validation never blocks a form, whose
// schema (zod) validates it instead.
type PasswordFieldProps = Omit<
  AriaTextFieldProps,
  "children" | "className" | "style" | "validationBehavior" | "validate" | "type"
> & {
  // The name of the field, above the box: a message.
  label: string;
  // A hint below the box.
  description?: string;
  // The error below the box, shown while isInvalid is set.
  errorMessage?: string;
  // What the browser and a password manager may fill in, as HTML's autocomplete: "current-password"
  // for the password that the user has, "new-password" for one that it chooses.
  autoComplete?: "current-password" | "new-password";
  // For a parent that focuses the input.
  ref?: Ref<HTMLInputElement>;
};

// A password input with its label, of React Aria Components, which takes its props, such as value,
// onChange and isRequired: <PasswordField label={m.passwordNew()} value={…} onChange={…} />. It hides
// the text, and a toggle button at its end shows it until it's pressed again. isInvalid with
// errorMessage shows the error below it. In a form of useAppForm, use the field's PasswordField
// (@/components/form), which binds it.
export function PasswordField({
  label,
  description,
  errorMessage,
  ref,
  ...props
}: PasswordFieldProps) {
  const [isRevealed, setRevealed] = useState(false);
  const Icon = isRevealed ? IconEyeOff : IconEye;

  return (
    <AriaTextField
      {...props}
      type={isRevealed ? "text" : "password"}
      validationBehavior="aria"
      className={fieldClassName}
    >
      <Label>{label}</Label>
      <Group className={styles.group}>
        <Input ref={ref} className={styles.input} />
        {/* The name stays, and aria-pressed tells whether the password shows. */}
        <ToggleButton
          aria-label={m.passwordShow()}
          isSelected={isRevealed}
          onChange={setRevealed}
          isDisabled={props.isDisabled}
          className={styles.toggle}
        >
          <Icon aria-hidden className={styles.toggleIcon} />
        </ToggleButton>
      </Group>
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
    </AriaTextField>
  );
}
