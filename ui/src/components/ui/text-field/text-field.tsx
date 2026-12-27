import { Input } from "react-aria-components/Input";
import { TextArea as AriaTextArea } from "react-aria-components/TextArea";
import { TextField as AriaTextField } from "react-aria-components/TextField";

import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";

import type { Ref } from "react";
import type { TextFieldProps as AriaTextFieldProps } from "react-aria-components/TextField";

import styles from "@/components/ui/text-field/text-field.module.css";

// The props that a text field and a text area share. validationBehavior is always "aria": the
// browser's own validation never blocks a form, whose schema (zod) validates it instead.
type FieldProps = Omit<
  AriaTextFieldProps,
  "children" | "className" | "style" | "validationBehavior" | "validate" | "type"
> & {
  // The name of the field, above the control: a message.
  label: string;
  // A hint below the control.
  description?: string;
  // The error below the control, shown while isInvalid is set.
  errorMessage?: string;
  // A sample of the value, shown while the field is empty: a message.
  placeholder?: string;
};

type TextFieldProps = FieldProps & {
  type?: "text" | "email" | "password" | "search" | "url" | "tel";
  // The size and font: default for a form's field, title for a page's large title, as a new
  // object's name in a details layout, in the size of InlineTextField's title, and code for a
  // form's field in the monospace font, as a key or a token.
  variant?: "default" | "title" | "code";
  // Names the input without showing the label, where the page shows its name already, as a
  // PropertyItem's label, or a title whose placeholder names it.
  isLabelHidden?: boolean;
  // For a parent that focuses the input.
  ref?: Ref<HTMLInputElement>;
};

// A text input with its label, of React Aria Components, which takes its props, such as value,
// onChange, isRequired and isDisabled: <TextField label={m.name()} value={…} onChange={…} />.
// isInvalid with errorMessage shows the error below it. In a form of useAppForm, use the field's
// TextField (@/components/form), which binds it.
export function TextField({
  label,
  description,
  errorMessage,
  placeholder,
  variant = "default",
  isLabelHidden = false,
  ref,
  ...props
}: TextFieldProps) {
  return (
    <AriaTextField
      {...props}
      aria-label={isLabelHidden ? label : undefined}
      validationBehavior="aria"
      className={fieldClassName}
    >
      {!isLabelHidden && <Label>{label}</Label>}
      <Input
        ref={ref}
        placeholder={placeholder}
        className={`${styles.control} ${variant === "title" ? styles.title : styles.input} ${variant === "code" ? styles.code : ""}`}
      />
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
    </AriaTextField>
  );
}

type TextAreaProps = FieldProps & {
  // The height in lines of text, which the user can drag larger.
  rows?: number;
  // The font: default for prose, code for a text in the monospace font, as a signing key to import.
  variant?: "default" | "code";
  // Names the text area without showing the label, where the page shows its name already, as a
  // section's heading.
  isLabelHidden?: boolean;
  // For a parent that focuses the text area.
  ref?: Ref<HTMLTextAreaElement>;
};

// A key isn't made of words: the browser's spellcheck flags it, and a phone's keyboard capitalizes
// and corrects it, which breaks it.
const codeTextAreaProps = { spellCheck: false, autoCapitalize: "off", autoCorrect: "off" } as const;

// A text input of several lines, with its label, such as a description: the same props as TextField,
// and rows for its height. For code with a language, such as a policy's source, use CodeEditor
// (@/components/ui/code-editor).
export function TextArea({
  label,
  description,
  errorMessage,
  placeholder,
  rows = 4,
  variant = "default",
  isLabelHidden = false,
  ref,
  ...props
}: TextAreaProps) {
  return (
    <AriaTextField
      {...props}
      // The hidden label names the text area; otherwise the caller's aria-label, if any, does.
      aria-label={isLabelHidden ? label : props["aria-label"]}
      validationBehavior="aria"
      className={fieldClassName}
    >
      {!isLabelHidden && <Label>{label}</Label>}
      <AriaTextArea
        ref={ref}
        rows={rows}
        placeholder={placeholder}
        {...(variant === "code" ? codeTextAreaProps : {})}
        className={`${styles.control} ${styles.textArea} ${variant === "code" ? styles.code : ""}`}
      />
      {description && <Description>{description}</Description>}
      <FieldError>{errorMessage}</FieldError>
    </AriaTextField>
  );
}
