import { useState } from "react";
import { z } from "zod/v4";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { ListBoxItem } from "@/components/ui/list-box";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { showToast } from "@/components/ui/toast";
import {
  optionOfSigningKeyId,
  signingKeyIdOfOption,
  unsignedOption,
} from "@/features/repositories/utils/repository-signing-key.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyOption } from "@/features/repositories/utils/repository-signing-key.ts";
import type { Key } from "react-aria-components/Select";

import styles from "@/features/repositories/components/change-signing-key-dialog.module.css";

type ChangeSigningKeyDialogProps = {
  // The repository's name, as the toast names it.
  name: string;
  // The key that the repository links now, null for none.
  signingKeyId: string | null;
  // The select's options, Unsigned first (signingKeyOptions).
  options: ReadonlyArray<SigningKeyOption>;
  // Saves the picked key, null to unlink, as useSaveRepositorySigningKey does: it rejects with
  // InlineEditError for a key that the API rejects, which shows on the select, and otherwise has
  // reported the failure itself, with a toast.
  onSave: (signingKeyId: string | null) => Promise<void>;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that changes the key that signs a repository: a select of the keys that the actor may
// link, with Unsigned first, which unlinks the key. It starts with the current key, and warns that
// clients need the new key's public key before the switch, and, once Unsigned is picked for a
// signed repository, that apt refuses a repository that becomes unsigned. An unchanged pick closes it without a
// request. Nothing closes it while the API saves the key, Cancel neither, since the key would change
// all the same. Once saved, a toast says so and the dialog closes; a failure keeps it open, with the
// API's rejection on the select or in a toast.
export function ChangeSigningKeyDialog({
  isOpen,
  onOpenChange,
  onSave,
  ...props
}: ChangeSigningKeyDialogProps) {
  const [isSaving, setSaving] = useState(false);
  const save = async (signingKeyId: string | null) => {
    setSaving(true);
    try {
      await onSave(signingKeyId);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={m.repositoryChangeSigningKey()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isSaving}
      isKeyboardDismissDisabled={isSaving}
      hasCloseButton={!isSaving}
    >
      {({ close }) => (
        <ChangeSigningKeyForm {...props} onSave={save} isSaving={isSaving} close={close} />
      )}
    </Modal>
  );
}

type ChangeSigningKeyFormProps = Omit<ChangeSigningKeyDialogProps, "isOpen" | "onOpenChange"> & {
  // Whether onSave runs, which disables Cancel.
  isSaving: boolean;
  close: () => void;
};

// The values of the dialog's form: the picked option, which the select always holds.
type ChangeSigningKeyFormValues = { option: Key | null };

const changeSigningKeyFormSchema = z.object({
  option: z.union([z.string(), z.number()]).nullable(),
});

// The dialog's form, inside the Modal, so that it starts anew from the current key each time the
// dialog opens.
function ChangeSigningKeyForm({
  name,
  signingKeyId,
  options,
  onSave,
  isSaving,
  close,
}: ChangeSigningKeyFormProps) {
  const current = optionOfSigningKeyId(signingKeyId);
  const defaultValues: ChangeSigningKeyFormValues = { option: current };

  const form = useAppForm({
    defaultValues,
    validators: { onChange: changeSigningKeyFormSchema },
    onSubmit: async ({ value, formApi }) => {
      const picked = value.option === null ? current : String(value.option);
      if (picked === current) {
        close();
        return;
      }
      const next = signingKeyIdOfOption(picked);
      try {
        await onSave(next);
      } catch (error) {
        if (error instanceof InlineEditError) {
          formApi.setErrorMap({ onSubmit: { fields: { option: error.message } } });
        }
        return;
      }
      showToast({
        title:
          next === null
            ? m.repositorySigningKeyUnlinked({ name })
            : m.repositorySigningKeyChanged({ name }),
        variant: "success",
      });
      close();
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            <Alert variant="warning">{m.repositorySigningKeyNote()}</Alert>
            <form.Subscribe selector={(state) => state.values.option}>
              {(option) =>
                current !== unsignedOption &&
                option === unsignedOption && (
                  <Alert variant="warning">{m.repositorySigningKeyUnlinkWarning()}</Alert>
                )
              }
            </form.Subscribe>
            <form.AppField name="option">
              {(field) => (
                <field.Select label={m.repositorySigningKey()} items={options}>
                  {(option) => (
                    <ListBoxItem id={option.id} description={option.description}>
                      {option.label}
                    </ListBoxItem>
                  )}
                </field.Select>
              )}
            </form.AppField>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isSaving} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.repositoryChangeSigningKeySubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
