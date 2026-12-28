import { createFormHook } from "@tanstack/react-form";

import { CheckboxGroup } from "@/components/form/checkbox-group.tsx";
import { Checkbox } from "@/components/form/checkbox.tsx";
import { ComboBox } from "@/components/form/combo-box.tsx";
import { DatePicker } from "@/components/form/date-picker.tsx";
import { FileField } from "@/components/form/file-field.tsx";
import { fieldContext, formContext } from "@/components/form/form-contexts.ts";
import { Form } from "@/components/form/form.tsx";
import { InlineTextField } from "@/components/form/inline-text-field.tsx";
import { NumberField } from "@/components/form/number-field.tsx";
import { PageActions } from "@/components/form/page-actions.tsx";
import { PasswordField } from "@/components/form/password-field.tsx";
import { Select } from "@/components/form/select.tsx";
import { SubmitButton } from "@/components/form/submit-button.tsx";
import { Switch } from "@/components/form/switch.tsx";
import { TextArea } from "@/components/form/text-area.tsx";
import { TextField } from "@/components/form/text-field.tsx";

// The form hook of the UI: useAppForm takes the options of TanStack Form's useForm, and its form
// renders the components below bound to a field (form.AppField) or to the form (form.AppForm).
// withForm splits a form into components. Register a new field or form component here,
// except one with a large library that few forms need, as CodeEditor (code-editor.tsx) and
// MarkdownEditor (markdown-editor.tsx).
export const { useAppForm, withForm } = createFormHook({
  fieldContext,
  formContext,
  fieldComponents: {
    TextField,
    TextArea,
    PasswordField,
    NumberField,
    InlineTextField,
    Checkbox,
    CheckboxGroup,
    Switch,
    Select,
    ComboBox,
    DatePicker,
    FileField,
  },
  formComponents: { Form, SubmitButton, PageActions },
});
