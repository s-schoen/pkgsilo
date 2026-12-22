import IconUpload from "@tabler/icons-react/icons/IconUpload";
import IconX from "@tabler/icons-react/icons/IconX";
import { useId, useRef } from "react";
import { FieldErrorContext } from "react-aria-components/FieldError";
import { FileTrigger } from "react-aria-components/FileTrigger";
import { InputContext } from "react-aria-components/Input";
import { LabelContext } from "react-aria-components/Label";
import { Provider } from "react-aria-components/slots";
import { TextContext } from "react-aria-components/Text";

import { Button } from "@/components/ui/button";
import { Description, FieldError, Label, fieldClassName } from "@/components/ui/field";
import { Tooltip, TooltipTrigger } from "@/components/ui/tooltip";
import { m } from "@/paraglide/messages.js";

import type { ValidationResult } from "react-aria-components/FieldError";

import styles from "@/components/ui/file-field/file-field.module.css";

type FileFieldProps = {
  // The name of the field, above the button: a message.
  label: string;
  // A hint below the button.
  description?: string;
  // The error below the button, shown while isInvalid is set.
  errorMessage?: string;
  isInvalid?: boolean;
  isDisabled?: boolean;
  // What the file picker offers: media types or extensions, such as ".deb"; other files can still
  // be picked in some browsers, so a form's schema checks the file.
  acceptedFileTypes?: ReadonlyArray<string>;
  // The chosen file, or null while there's none.
  value: File | null;
  onChange: (file: File | null) => void;
  // When the button loses the focus.
  onBlur?: () => void;
};

// The validity that React Aria's FieldError reads: only whether the field is invalid.
function validity(isInvalid: boolean): ValidityState {
  return {
    badInput: false,
    customError: isInvalid,
    patternMismatch: false,
    rangeOverflow: false,
    rangeUnderflow: false,
    stepMismatch: false,
    tooLong: false,
    tooShort: false,
    typeMismatch: false,
    valid: !isInvalid,
    valueMissing: false,
  };
}

// A field that picks one file, through React Aria's FileTrigger: a button that opens the browser's
// file picker (the label opens it too), and the chosen file's name next to it, with a button that
// removes it:
// <FileField label={m.packageFile()} acceptedFileTypes={[".deb"]} value={…} onChange={…} />.
// The button is named by the label and its text, and described by the file's name, the description
// and the error. React Aria has no file field, so it provides the label, the description and the
// error with the contexts that its fields provide, which link them to the button. In a form of
// useAppForm, use the field's FileField (@/components/form), which binds it.
export function FileField({
  label,
  description,
  errorMessage,
  isInvalid = false,
  isDisabled,
  acceptedFileTypes,
  value,
  onChange,
  onBlur,
}: FileFieldProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const chooseRef = useRef<HTMLButtonElement>(null);
  const id = useId();
  const ids = {
    label: `${id}-label`,
    input: `${id}-input`,
    button: `${id}-button`,
    file: `${id}-file`,
    description: `${id}-description`,
    error: `${id}-error`,
  };
  const validation: ValidationResult = {
    isInvalid,
    validationErrors: isInvalid && errorMessage ? [errorMessage] : [],
    validationDetails: validity(isInvalid),
  };
  const describedBy = [ids.file];
  if (description) {
    describedBy.push(ids.description);
  }
  if (isInvalid) {
    describedBy.push(ids.error);
  }

  const remove = () => {
    // The input forgets the file too: the browser reports no change when the user chooses the one
    // that it still holds.
    if (inputRef.current) {
      inputRef.current.value = "";
    }
    onChange(null);
    // The remove button goes with the file, and the focus with it.
    chooseRef.current?.focus();
  };

  return (
    <Provider
      values={[
        [LabelContext, { id: ids.label, htmlFor: ids.input }],
        // The FileTrigger's hidden input, which the label points to, so that the label opens the
        // picker too: FileTrigger takes no id, but renders React Aria's Input.
        [InputContext, { id: ids.input, ref: inputRef }],
        [
          TextContext,
          { slots: { description: { id: ids.description }, errorMessage: { id: ids.error } } },
        ],
        [FieldErrorContext, validation],
      ]}
    >
      <div className={fieldClassName}>
        <Label>{label}</Label>
        <div className={styles.control}>
          <FileTrigger
            acceptedFileTypes={acceptedFileTypes}
            onSelect={(files) => {
              const file = files?.item(0);
              if (file) {
                onChange(file);
              }
            }}
          >
            <Button
              ref={chooseRef}
              variant="secondary"
              icon={IconUpload}
              id={ids.button}
              aria-labelledby={`${ids.label} ${ids.button}`}
              aria-describedby={describedBy.join(" ")}
              isDisabled={isDisabled}
              onBlur={onBlur}
            >
              {m.fileFieldChoose()}
            </Button>
          </FileTrigger>
          <span id={ids.file} className={value ? styles.file : `${styles.file} ${styles.empty}`}>
            {value?.name ?? m.fileFieldEmpty()}
          </span>
          {value && (
            <TooltipTrigger>
              <Button
                variant="ghost"
                size="sm"
                icon={IconX}
                aria-label={m.fileFieldRemove({ name: value.name })}
                isDisabled={isDisabled}
                onPress={remove}
              />
              <Tooltip>{m.fileFieldRemove({ name: value.name })}</Tooltip>
            </TooltipTrigger>
          )}
        </div>
        {description && <Description>{description}</Description>}
        <FieldError>{errorMessage}</FieldError>
      </div>
    </Provider>
  );
}
