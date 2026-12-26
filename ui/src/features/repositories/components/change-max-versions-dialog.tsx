import { useAppForm } from "@/components/form/use-app-form.ts";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { MaxVersionsField } from "@/features/repositories/components/max-versions-field.tsx";
import { useSaveMaxVersions } from "@/features/repositories/hooks/use-save-max-versions.ts";
import {
  changeMaxVersionsFormSchema,
  maxVersionsOf,
} from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { ChangeMaxVersionsFormValues } from "@/features/repositories/utils/repository-schema.ts";

type ChangeMaxVersionsDialogProps = {
  // The repository of the distribution, and the distribution's name.
  repositoryId: string;
  name: string;
  // How many versions of each package the distribution keeps now, 0 for all.
  maxVersions: number;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that changes how many versions of each package a distribution keeps. It starts with
// the current limit, and an unchanged one closes it without a request. It asks for no confirmation,
// since saving removes nothing: its field says when older versions get deleted. Nothing closes it
// while the API saves the limit, Cancel neither, since the limit would change all the same. A toast
// reports the outcome (useSaveMaxVersions): once saved, the dialog closes; a failure keeps it open,
// with the number.
export function ChangeMaxVersionsDialog({
  repositoryId,
  name,
  maxVersions,
  isOpen,
  onOpenChange,
}: ChangeMaxVersionsDialogProps) {
  const { save, isPending: isSaving } = useSaveMaxVersions(repositoryId, name);

  return (
    <Modal
      title={m.repositoryDistributionChangeMaxVersions()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isSaving}
      isKeyboardDismissDisabled={isSaving}
      hasCloseButton={!isSaving}
    >
      {({ close }) => (
        <ChangeMaxVersionsForm
          maxVersions={maxVersions}
          save={save}
          isSaving={isSaving}
          close={close}
        />
      )}
    </Modal>
  );
}

type ChangeMaxVersionsFormProps = {
  maxVersions: number;
  // Saves the limit (useSaveMaxVersions), and whether it does so at the moment, which disables
  // Cancel.
  save: ReturnType<typeof useSaveMaxVersions>["save"];
  isSaving: boolean;
  close: () => void;
};

// The dialog's form, inside the Modal, so that it starts anew from the current limit each time the
// dialog opens.
function ChangeMaxVersionsForm({ maxVersions, save, isSaving, close }: ChangeMaxVersionsFormProps) {
  const defaultValues: ChangeMaxVersionsFormValues = { maxVersions };
  const form = useAppForm({
    defaultValues,
    validators: { onChange: changeMaxVersionsFormSchema },
    onSubmit: async ({ value }) => {
      const next = maxVersionsOf(value.maxVersions);
      if (next === maxVersions || (await save(next))) {
        close();
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <form.AppField name="maxVersions">{() => <MaxVersionsField />}</form.AppField>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isSaving} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.repositoryDistributionChangeMaxVersionsSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
