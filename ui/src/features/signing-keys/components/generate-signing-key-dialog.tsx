import { getLocalTimeZone, today } from "@internationalized/date";
import { useState } from "react";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { useGenerateSigningKey } from "@/features/signing-keys/hooks/use-generate-signing-key.ts";
import {
  generateSigningKeyFormSchema,
  generateSigningKeyRequest,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
import type { GenerateSigningKeyFormValues } from "@/features/signing-keys/utils/signing-key-schema.ts";

import styles from "@/features/signing-keys/components/signing-key-dialog.module.css";

// The fewest lines of the description's editor, and those that it grows to before it scrolls.
const descriptionMinLines = 2;
const descriptionMaxLines = 8;

type GenerateSigningKeyDialogProps = {
  // The editor of the key's description, which the page loads on demand, since CodeMirror is large;
  // without it, as when the actor may not set the description, the field hides.
  DescriptionEditor?: typeof MarkdownEditor;
  // Whether the actor may set the key's expiry: without, the field hides.
  canCreateExpiry: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that generates a signing key: its name, a description, the name and email of its user
// ID, which can't change later, and an optional expiry, a day after today, at whose start the key
// expires; without one, it never does. Generating an RSA-4096 key takes a few seconds: meanwhile
// the button shows a spinner, a notice says to wait, and nothing closes the dialog, Cancel neither,
// since the key would then come once the dialog has gone. Once generated, a toast says so and the
// dialog closes. A failure keeps the input: a taken name or a member that the API rejects shows on
// its field, a denied generation or any other failure above the fields. Each time the dialog opens,
// it starts with an empty form.
export function GenerateSigningKeyDialog({
  DescriptionEditor,
  canCreateExpiry,
  isOpen,
  onOpenChange,
}: GenerateSigningKeyDialogProps) {
  const { generate, isPending: isGenerating } = useGenerateSigningKey();

  return (
    <Modal
      title={m.signingKeyGenerate()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isGenerating}
      isKeyboardDismissDisabled={isGenerating}
      hasCloseButton={!isGenerating}
    >
      {({ close }) => (
        <GenerateSigningKeyForm
          DescriptionEditor={DescriptionEditor}
          canCreateExpiry={canCreateExpiry}
          generate={generate}
          isGenerating={isGenerating}
          close={close}
        />
      )}
    </Modal>
  );
}

type GenerateSigningKeyFormProps = Pick<
  GenerateSigningKeyDialogProps,
  "DescriptionEditor" | "canCreateExpiry"
> & {
  // Generates the key (useGenerateSigningKey), and whether it does so at the moment, which disables
  // Cancel and shows the notice.
  generate: ReturnType<typeof useGenerateSigningKey>["generate"];
  isGenerating: boolean;
  close: () => void;
};

const defaultValues: GenerateSigningKeyFormValues = {
  name: "",
  description: "",
  userName: "",
  userEmail: "",
  expiresOn: null,
};

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function GenerateSigningKeyForm({
  DescriptionEditor,
  canCreateExpiry,
  generate,
  isGenerating,
  close,
}: GenerateSigningKeyFormProps) {
  // The failure that no field explains, until the next generation.
  const [failure, setFailure] = useState<string>();
  // The first day that the expiry may pick: tomorrow, whose start is in the future.
  const [minDay] = useState(() => today(getLocalTimeZone()).add({ days: 1 }));

  const form = useAppForm({
    defaultValues,
    validators: { onChange: generateSigningKeyFormSchema(minDay) },
    onSubmit: async ({ value, formApi }) => {
      setFailure(undefined);
      const result = await generate(
        generateSigningKeyRequest(value, {
          description: DescriptionEditor !== undefined,
          expiresAt: canCreateExpiry,
        }),
      );
      if (result.status === "created") {
        close();
        return;
      }
      if (result.status !== "rejected") {
        return;
      }
      if ("message" in result) {
        setFailure(result.message);
        return;
      }
      // The fields' next valid change clears them. The expiry shows on the picked day.
      const { expiresAt, ...fields } = result.fields;
      formApi.setErrorMap({
        onSubmit: {
          fields: expiresAt === undefined ? fields : { ...fields, expiresOn: expiresAt },
        },
      });
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            {failure !== undefined && <Alert>{failure}</Alert>}
            {isGenerating && <Alert variant="info">{m.signingKeyGenerating()}</Alert>}
            <form.AppField name="name">
              {(field) => (
                <field.TextField label={m.signingKeyName()} description={m.signingKeyNameHint()} />
              )}
            </form.AppField>
            {DescriptionEditor !== undefined && (
              <form.AppField name="description">
                {() => (
                  <DescriptionEditor
                    label={m.signingKeyDescription()}
                    minLines={descriptionMinLines}
                    maxLines={descriptionMaxLines}
                  />
                )}
              </form.AppField>
            )}
            <form.AppField name="userName">
              {(field) => (
                <field.TextField
                  label={m.signingKeyUserName()}
                  description={m.signingKeyUserNameHint()}
                />
              )}
            </form.AppField>
            <form.AppField name="userEmail">
              {(field) => (
                <field.TextField
                  label={m.signingKeyUserEmail()}
                  type="email"
                  description={m.signingKeyUserEmailHint()}
                />
              )}
            </form.AppField>
            {canCreateExpiry && (
              <form.AppField name="expiresOn">
                {(field) => (
                  <field.DatePicker
                    label={m.signingKeyExpiresOn()}
                    description={m.signingKeyExpiresOnHint()}
                    minValue={minDay}
                  />
                )}
              </form.AppField>
            )}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isGenerating} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.signingKeyGenerateSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
