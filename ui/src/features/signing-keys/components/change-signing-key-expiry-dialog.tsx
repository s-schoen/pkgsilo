import { CalendarDate, getLocalTimeZone, today } from "@internationalized/date";
import { useState } from "react";
import { z } from "zod/v4";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { showToast } from "@/components/ui/toast";
import {
  dayOfExpiresAt,
  expiresAtOfDay,
  signingKeyExpiresOnSchema,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/signing-keys/components/signing-key-dialog.module.css";

type ChangeSigningKeyExpiryDialogProps = {
  // The key's name, as the toast names it.
  name: string;
  // The key's current expiry, null for never.
  expiresAt: string | null;
  // Saves the new expiry, as useSaveSigningKeyField does: it rejects with InlineEditError for a
  // value that the API rejects, which shows on the field that holds it, and otherwise has reported the failure
  // itself, as with a toast.
  onSave: (expiresAt: string | null) => Promise<void>;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that changes a signing key's expiry: a day after today, at whose start the key
// expires, or Never expires. It starts with the current expiry's day and
// says that clients need the refreshed public key after the change, since the key re-issues its
// self-signatures. An unchanged day closes it without a request. Nothing closes it while the API
// saves the expiry, Cancel neither, since the expiry would change all the same. Once saved, a toast
// says so and the dialog closes; a failure keeps it open, with the API's rejection on the day, or on
// Never expires while that's checked, which hides the day.
export function ChangeSigningKeyExpiryDialog({
  isOpen,
  onOpenChange,
  onSave,
  ...props
}: ChangeSigningKeyExpiryDialogProps) {
  const [isSaving, setSaving] = useState(false);
  const save = async (expiresAt: string | null) => {
    setSaving(true);
    try {
      await onSave(expiresAt);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={m.signingKeyChangeExpiry()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isSaving}
      isKeyboardDismissDisabled={isSaving}
      hasCloseButton={!isSaving}
    >
      {({ close }) => (
        <ChangeExpiryForm {...props} onSave={save} isSaving={isSaving} close={close} />
      )}
    </Modal>
  );
}

type ChangeExpiryFormProps = Omit<ChangeSigningKeyExpiryDialogProps, "isOpen" | "onOpenChange"> & {
  // Whether onSave runs, which disables Cancel.
  isSaving: boolean;
  close: () => void;
};

// The values of the dialog's form: whether the key never expires, else the day that it expires on.
type ChangeExpiryFormValues = { never: boolean; expiresOn: CalendarDate | null };

// The rules of the dialog's form: never, whatever the hidden day holds, such as the past day of an
// expired key, or a day from minDay on.
function changeExpiryFormSchema(minDay: CalendarDate) {
  const daySchema = signingKeyExpiresOnSchema(minDay);
  return z
    .object({ never: z.boolean(), expiresOn: z.instanceof(CalendarDate).nullable() })
    .refine(({ never, expiresOn }) => never || expiresOn !== null, {
      path: ["expiresOn"],
      error: () => m.signingKeyExpiresOnRequired(),
    })
    .refine(({ never, expiresOn }) => never || daySchema.safeParse(expiresOn).success, {
      path: ["expiresOn"],
      error: () => m.signingKeyExpiresOnPast(),
    });
}

// The dialog's form, inside the Modal, so that it starts anew from the current expiry each time the
// dialog opens: Never expires, checked for a key that never does, or else the day, which hides
// while Never expires is checked.
function ChangeExpiryForm({ name, expiresAt, onSave, isSaving, close }: ChangeExpiryFormProps) {
  // The first day that the expiry may pick: tomorrow, whose start is in the future.
  const [minDay] = useState(() => today(getLocalTimeZone()).add({ days: 1 }));
  const [current] = useState(() => dayOfExpiresAt(expiresAt));

  const defaultValues: ChangeExpiryFormValues = { never: current === null, expiresOn: current };

  const form = useAppForm({
    defaultValues,
    validators: { onChange: changeExpiryFormSchema(minDay) },
    onSubmit: async ({ value, formApi }) => {
      const day = value.never ? null : value.expiresOn;
      const isUnchanged =
        day === null || current === null ? day === current : day.compare(current) === 0;
      if (isUnchanged) {
        close();
        return;
      }
      try {
        await onSave(expiresAtOfDay(day));
      } catch (error) {
        if (error instanceof InlineEditError) {
          const field = value.never ? "never" : "expiresOn";
          formApi.setErrorMap({ onSubmit: { fields: { [field]: error.message } } });
        }
        return;
      }
      showToast({ title: m.signingKeyExpiryChanged({ name }), variant: "success" });
      close();
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            <Alert variant="info">{m.signingKeyExpiryNote()}</Alert>
            <form.AppField name="never">
              {(field) => <field.Checkbox label={m.signingKeyNeverExpires()} />}
            </form.AppField>
            <form.Subscribe selector={(state) => state.values.never}>
              {(never) =>
                !never && (
                  <form.AppField name="expiresOn">
                    {(field) => (
                      <field.DatePicker
                        label={m.signingKeyNewExpiresOn()}
                        description={m.signingKeyNewExpiresOnHint()}
                        minValue={minDay}
                      />
                    )}
                  </form.AppField>
                )
              }
            </form.Subscribe>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isSaving} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.signingKeyChangeExpirySubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
