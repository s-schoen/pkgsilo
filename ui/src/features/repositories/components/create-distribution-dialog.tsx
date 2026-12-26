import { useAppForm } from "@/components/form/use-app-form.ts";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { MaxVersionsField } from "@/features/repositories/components/max-versions-field.tsx";
import { useCreateDistribution } from "@/features/repositories/hooks/use-create-distribution.ts";
import {
  maxVersionsOf,
  newDistributionFormSchema,
} from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { NewDistributionFormValues } from "@/features/repositories/utils/repository-schema.ts";

import styles from "@/features/repositories/components/create-distribution-dialog.module.css";

type CreateDistributionDialogProps = {
  // The repository that the dialog creates a distribution in.
  repositoryId: string;
  // Whether the user may give the distribution a limit of versions, which needs what changing it
  // later needs (canUpdateDistribution); without it, the dialog leaves the field out.
  canLimitVersions: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that creates a distribution in a repository: its name, which can't change once it
// exists, and, where the user may limit them, how many versions of each package it keeps, all of
// them at first. A name that the repository has already shows on the field; any other failure shows
// a toast (useCreateDistribution). Either way, the dialog keeps the values. Once created, a toast
// says so and the dialog closes. Nothing closes it while the API creates the distribution, Cancel
// neither, since the outcome would then come once the dialog has gone. Each time the dialog opens,
// it starts anew.
export function CreateDistributionDialog({
  repositoryId,
  canLimitVersions,
  isOpen,
  onOpenChange,
}: CreateDistributionDialogProps) {
  const { create, isPending: isCreating } = useCreateDistribution(repositoryId);

  return (
    <Modal
      title={m.repositoryDistributionNew()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isCreating}
      isKeyboardDismissDisabled={isCreating}
      hasCloseButton={!isCreating}
    >
      {({ close }) => (
        <CreateDistributionForm
          canLimitVersions={canLimitVersions}
          create={create}
          isCreating={isCreating}
          close={close}
        />
      )}
    </Modal>
  );
}

type CreateDistributionFormProps = {
  canLimitVersions: boolean;
  // Creates the distribution (useCreateDistribution), and whether it does so at the moment, which
  // disables Cancel.
  create: ReturnType<typeof useCreateDistribution>["create"];
  isCreating: boolean;
  close: () => void;
};

const defaultValues: NewDistributionFormValues = { name: "", maxVersions: 0 };

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function CreateDistributionForm({
  canLimitVersions,
  create,
  isCreating,
  close,
}: CreateDistributionFormProps) {
  const form = useAppForm({
    defaultValues,
    validators: { onChange: newDistributionFormSchema },
    onSubmit: async ({ value, formApi }) => {
      const result = await create(value.name, maxVersionsOf(value.maxVersions));
      if (result.status === "name-taken") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { name: m.repositoryDistributionNameTaken() } },
        });
        return;
      }
      if (result.status === "created") {
        close();
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            <form.AppField name="name">
              {(field) => (
                <field.TextField
                  label={m.repositoryDistributionName()}
                  description={m.repositoryDistributionNameHint()}
                />
              )}
            </form.AppField>
            {canLimitVersions && (
              <form.AppField name="maxVersions">{() => <MaxVersionsField />}</form.AppField>
            )}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isCreating} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.repositoryDistributionCreate()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
