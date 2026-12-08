import { useState } from "react";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { useImportSigningKey } from "@/features/signing-keys/hooks/use-import-signing-key.ts";
import {
  importSigningKeyFormSchema,
  importSigningKeyRequest,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { ImportSigningKeyFormValues } from "@/features/signing-keys/utils/signing-key-schema.ts";

import styles from "@/features/signing-keys/components/signing-key-dialog.module.css";

// The extensions of the files that the picker offers: what gpg --armor writes, by habit. The
// import reads a file as text, and the API takes armored keys only, so it leaves out .gpg and
// .pgp, which hold binary keys by habit.
const keyFileTypes = [".asc", ".key", ".txt"];

type ImportSigningKeyDialogProps = {
  // Whether the actor may set the key's description: without, the field hides.
  canCreateDescription: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that imports a signing key: its name, a description, the armored private key, as a
// chosen file or pasted text, and the passphrase that protects it, if any, which decrypts it once
// and isn't kept. While the API imports it, the button shows a spinner and nothing closes the
// dialog, Cancel neither. Once imported, a toast says so and the dialog closes. A failure keeps the
// input: a taken name shows on the name, a key that can't sign repositories (with the API's reason)
// or that pkgsilo has already on the key, a denied import or any other failure above the fields.
// Each time the dialog opens, it starts with an empty form.
export function ImportSigningKeyDialog({
  canCreateDescription,
  isOpen,
  onOpenChange,
}: ImportSigningKeyDialogProps) {
  const { importKey, isPending: isImporting } = useImportSigningKey();

  return (
    <Modal
      title={m.signingKeyImport()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isImporting}
      isKeyboardDismissDisabled={isImporting}
      hasCloseButton={!isImporting}
    >
      {({ close }) => (
        <ImportSigningKeyForm
          canCreateDescription={canCreateDescription}
          importKey={importKey}
          isImporting={isImporting}
          close={close}
        />
      )}
    </Modal>
  );
}

type ImportSigningKeyFormProps = {
  canCreateDescription: boolean;
  // Imports the key (useImportSigningKey), and whether it does so at the moment, which disables
  // Cancel.
  importKey: ReturnType<typeof useImportSigningKey>["importKey"];
  isImporting: boolean;
  close: () => void;
};

const defaultValues: ImportSigningKeyFormValues = {
  name: "",
  description: "",
  file: null,
  privateKey: "",
  passphrase: "",
};

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function ImportSigningKeyForm({
  canCreateDescription,
  importKey,
  isImporting,
  close,
}: ImportSigningKeyFormProps) {
  // The failure that no field explains, until the next import.
  const [failure, setFailure] = useState<string>();

  const form = useAppForm({
    defaultValues,
    validators: { onChange: importSigningKeyFormSchema },
    onSubmit: async ({ value, formApi }) => {
      setFailure(undefined);
      const privateKey = value.file === null ? value.privateKey : await value.file.text();
      const result = await importKey(
        importSigningKeyRequest(value, privateKey, canCreateDescription),
      );
      if (result.status === "created") {
        close();
        return;
      }
      if (result.status !== "rejected") {
        return;
      }
      if (result.field === undefined) {
        setFailure(result.message);
        return;
      }
      // The field's next valid change clears it. The key's failure shows where it came from.
      const field =
        result.field === "key" ? (value.file === null ? "privateKey" : "file") : result.field;
      formApi.setErrorMap({ onSubmit: { fields: { [field]: result.message } } });
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            {failure !== undefined && <Alert>{failure}</Alert>}
            <form.AppField name="name">
              {(field) => (
                <field.TextField label={m.signingKeyName()} description={m.signingKeyNameHint()} />
              )}
            </form.AppField>
            {canCreateDescription && (
              <form.AppField name="description">
                {(field) => <field.TextArea label={m.signingKeyDescription()} rows={2} />}
              </form.AppField>
            )}
            <form.AppField name="file">
              {(field) => (
                <field.FileField
                  label={m.signingKeyImportFile()}
                  description={m.signingKeyImportFileHint()}
                  acceptedFileTypes={keyFileTypes}
                />
              )}
            </form.AppField>
            <form.AppField name="privateKey">
              {(field) => (
                <field.TextArea
                  label={m.signingKeyImportArmor()}
                  description={m.signingKeyImportArmorHint()}
                  variant="code"
                  rows={4}
                />
              )}
            </form.AppField>
            <form.AppField name="passphrase">
              {(field) => (
                <field.PasswordField
                  label={m.signingKeyImportPassphrase()}
                  description={m.signingKeyImportPassphraseHint()}
                />
              )}
            </form.AppField>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isImporting} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.signingKeyImportSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
