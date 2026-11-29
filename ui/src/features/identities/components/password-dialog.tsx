import { useAppForm } from "@/components/form/use-app-form.ts";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { useSetPassword } from "@/features/identities/hooks/use-set-password.ts";
import { passwordFormSchema } from "@/features/identities/utils/password-schema.ts";
import { m } from "@/paraglide/messages.js";

import type {
  PasswordFormValues,
  PasswordMode,
} from "@/features/identities/utils/password-schema.ts";

import styles from "@/features/identities/components/password-dialog.module.css";

type PasswordDialogProps = {
  // The identity whose password the dialog sets, and its name.
  identityId: string;
  name: string;
  // reset sets it without the current password, which also sets a first one; change asks for it.
  mode: PasswordMode;
  // Whether the identity is the signed-in one: a reset of another's says that it signs it out.
  isSelf: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
  // Follows a set password, once the dialog has closed: the API has ended every session of the
  // identity, the actor's own too if it's the signed-in one.
  onSet: () => void;
};

// The dialog that resets or changes an identity's password: (the current password,) the new one and
// its confirmation, each with a toggle that shows it. It checks only that the new password isn't
// empty and that both match, as the API has no other rules. A current password that the API rejects
// shows on its field; any other failure shows a toast (useSetPassword). Either way, the dialog
// keeps the input. The form starts empty each time it opens.
export function PasswordDialog({ isOpen, onOpenChange, ...props }: PasswordDialogProps) {
  const title = props.mode === "reset" ? m.passwordResetTitle() : m.passwordChangeTitle();
  return (
    <Modal title={title} size="sm" isOpen={isOpen} onOpenChange={onOpenChange}>
      {({ close }) => <PasswordForm {...props} close={close} />}
    </Modal>
  );
}

type PasswordFormProps = Omit<PasswordDialogProps, "isOpen" | "onOpenChange"> & {
  close: () => void;
};

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function PasswordForm({ identityId, name, mode, isSelf, onSet, close }: PasswordFormProps) {
  const setPassword = useSetPassword(identityId);
  const defaultValues: PasswordFormValues = {
    currentPassword: "",
    newPassword: "",
    confirmPassword: "",
  };
  const form = useAppForm({
    defaultValues,
    validators: { onChange: passwordFormSchema(mode) },
    onSubmit: async ({ value, formApi }) => {
      const result = await setPassword(
        mode === "change"
          ? { newPassword: value.newPassword, currentPassword: value.currentPassword }
          : { newPassword: value.newPassword },
      );
      if (result === "current-password-rejected" && mode === "change") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { currentPassword: m.passwordWrongCurrent() } },
        });
        return;
      }
      if (result === "set") {
        close();
        onSet();
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            {mode === "reset" && !isSelf && (
              <p className={styles.warning}>{m.passwordResetSignsOut({ name })}</p>
            )}
            {mode === "change" && (
              <form.AppField name="currentPassword">
                {(field) => (
                  <field.PasswordField
                    label={m.passwordCurrent()}
                    autoComplete="current-password"
                  />
                )}
              </form.AppField>
            )}
            <form.AppField name="newPassword">
              {(field) => (
                <field.PasswordField label={m.passwordNew()} autoComplete="new-password" />
              )}
            </form.AppField>
            <form.AppField name="confirmPassword">
              {(field) => (
                <field.PasswordField label={m.passwordConfirm()} autoComplete="new-password" />
              )}
            </form.AppField>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={mode === "reset" ? m.passwordReset() : m.passwordChange()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
