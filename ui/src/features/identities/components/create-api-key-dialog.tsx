import { getLocalTimeZone, today } from "@internationalized/date";
import { useState } from "react";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import { ListBoxItem } from "@/components/ui/list-box";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { TextField } from "@/components/ui/text-field";
import { useCreateAPIKey } from "@/features/identities/hooks/use-create-api-key.ts";
import {
  apiKeyExpiries,
  createAPIKeyFormSchema,
  createAPIKeyRequest,
  defaultAPIKeyExpiry,
} from "@/features/identities/utils/api-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type {
  APIKeyExpiry,
  CreateAPIKeyFormValues,
} from "@/features/identities/utils/api-key-schema.ts";

import styles from "@/features/identities/components/create-api-key-dialog.module.css";

type CreateAPIKeyDialogProps = {
  // The identity whose API key the dialog creates.
  identityId: string;
  // Whether the actor may set the key's expiry: without, the field hides, and the key never
  // expires.
  canSetExpiry: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that creates an API key, in two steps. First a form: the name and, where the actor
// may set it, the expiry: 30, 90 (at first) or 365 days from the moment it's sent, never, or a
// picked day after today. A member that the API rejects shows on its field; any other failure shows
// a toast (useCreateAPIKey). Either way, the form keeps the input. Then the key itself, which no
// other response shows, read-only with a button that copies it, and only Done, which closes the
// dialog: while the key shows, neither Escape nor a click outside closes it. Nothing closes it while
// the API creates the key, Cancel neither, since the key would then come once the dialog has gone.
// Each time the dialog opens, it starts with an empty form.
export function CreateAPIKeyDialog({
  identityId,
  canSetExpiry,
  isOpen,
  onOpenChange,
}: CreateAPIKeyDialogProps) {
  const { create, isPending: isCreating } = useCreateAPIKey(identityId);
  const [key, setKey] = useState<string>();
  // Forgets the last key once the dialog opens again; it shows until the dialog has left.
  const [wasOpen, setWasOpen] = useState(isOpen);
  if (isOpen !== wasOpen) {
    setWasOpen(isOpen);
    if (isOpen) {
      setKey(undefined);
    }
  }
  const isRevealing = key !== undefined;
  // Neither Escape, a click outside nor a close button closes the dialog.
  const isLocked = isCreating || isRevealing;

  return (
    <Modal
      title={isRevealing ? m.apiKeyCreatedTitle() : m.apiKeyCreate()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isLocked}
      isKeyboardDismissDisabled={isLocked}
      hasCloseButton={!isLocked}
    >
      {({ close }) =>
        isRevealing ? (
          <APIKeyReveal apiKey={key} onDone={close} />
        ) : (
          <CreateAPIKeyForm
            create={create}
            isCreating={isCreating}
            canSetExpiry={canSetExpiry}
            onCreated={setKey}
            close={close}
          />
        )
      }
    </Modal>
  );
}

type CreateAPIKeyFormProps = {
  // Creates the key (useCreateAPIKey), and whether it does so at the moment, which disables Cancel.
  create: ReturnType<typeof useCreateAPIKey>["create"];
  isCreating: boolean;
  canSetExpiry: boolean;
  // Gets the created key.
  onCreated: (key: string) => void;
  close: () => void;
};

// The labels of the expiries, as the Select's items.
function expiryItems(): Array<{ id: APIKeyExpiry; label: string }> {
  const labels: Record<APIKeyExpiry, string> = {
    "30": m.apiKeyExpiryDays({ days: 30 }),
    "90": m.apiKeyExpiryDays({ days: 90 }),
    "365": m.apiKeyExpiryDays({ days: 365 }),
    never: m.apiKeyExpiryNever(),
    custom: m.apiKeyExpiryCustom(),
  };
  return apiKeyExpiries.map((id) => ({ id, label: labels[id] }));
}

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function CreateAPIKeyForm({
  create,
  isCreating,
  canSetExpiry,
  onCreated,
  close,
}: CreateAPIKeyFormProps) {
  // The first day that a custom expiry may pick: tomorrow, whose start is in the future.
  const [minDay] = useState(() => today(getLocalTimeZone()).add({ days: 1 }));
  const defaultValues: CreateAPIKeyFormValues = {
    name: "",
    expiry: defaultAPIKeyExpiry,
    expiresOn: null,
  };
  const form = useAppForm({
    defaultValues,
    validators: { onChange: createAPIKeyFormSchema(minDay) },
    onSubmit: async ({ value, formApi }) => {
      const result = await create(createAPIKeyRequest(value, canSetExpiry));
      if (result.status === "invalid") {
        // The fields' next valid change clears them. An expiry that the API rejects shows on the
        // picked day, or on the expiry itself where no day was picked.
        const errors: Partial<Record<keyof CreateAPIKeyFormValues, string>> = {};
        if (result.fields.includes("name")) {
          errors.name = m.apiKeyNameInvalid();
        }
        if (result.fields.includes("expiresAt")) {
          errors[value.expiry === "custom" ? "expiresOn" : "expiry"] = m.apiKeyExpiresOnPast();
        }
        formApi.setErrorMap({ onSubmit: { fields: errors } });
        return;
      }
      if (result.status === "created") {
        onCreated(result.key);
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            <form.AppField name="name">
              {(field) => <field.TextField label={m.apiKeyName()} />}
            </form.AppField>
            {canSetExpiry && (
              <>
                <form.AppField name="expiry">
                  {(field) => (
                    <field.Select label={m.apiKeyExpiration()} items={expiryItems()}>
                      {(item) => <ListBoxItem id={item.id}>{item.label}</ListBoxItem>}
                    </field.Select>
                  )}
                </form.AppField>
                <form.Subscribe selector={(state) => state.values.expiry}>
                  {(expiry) =>
                    expiry === "custom" && (
                      <form.AppField name="expiresOn">
                        {(field) => (
                          <field.DatePicker label={m.apiKeyExpiresOn()} minValue={minDay} />
                        )}
                      </form.AppField>
                    )
                  }
                </form.Subscribe>
              </>
            )}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isCreating} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.apiKeyCreateSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}

type APIKeyRevealProps = {
  // The created key, in full.
  apiKey: string;
  onDone: () => void;
};

// The created key, read-only in the monospace font, with its copy button and the warning that it
// won't show again.
function APIKeyReveal({ apiKey, onDone }: APIKeyRevealProps) {
  return (
    <>
      <ModalBody>
        <div className={styles.fields}>
          <Alert variant="info">{m.apiKeyCopyNow()}</Alert>
          <div className={styles.key}>
            <TextField label={m.apiKey()} value={apiKey} variant="code" isReadOnly />
            <CopyButton value={apiKey} label={m.apiKeyCopy()} />
          </div>
        </div>
      </ModalBody>
      <ModalFooter>
        <Button onPress={onDone}>{m.done()}</Button>
      </ModalFooter>
    </>
  );
}
