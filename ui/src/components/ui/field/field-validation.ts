import type { ValidationResult } from "react-aria-components/FieldError";

// The validation that FieldError reads from React Aria's FieldErrorContext, for a field that wraps no
// React Aria field, which would provide it. FieldError reads only whether the field is invalid.
export function fieldValidation(isInvalid: boolean, errorMessage?: string): ValidationResult {
  return {
    isInvalid,
    validationErrors: isInvalid && errorMessage ? [errorMessage] : [],
    validationDetails: {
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
    },
  };
}
