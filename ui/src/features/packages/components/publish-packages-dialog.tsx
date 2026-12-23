import { useStore } from "@tanstack/react-form";
import { useState } from "react";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ListBoxItem } from "@/components/ui/list-box";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { usePublishPackages } from "@/features/packages/hooks/use-publish-packages.ts";
import { publishPackagesFormSchema } from "@/features/packages/utils/publish-packages-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { PublishPackagesFormValues } from "@/features/packages/utils/publish-packages-schema.ts";

import styles from "@/features/packages/components/publish-packages-dialog.module.css";

type PublishPackagesDialogProps = {
  // The repository that holds the packages.
  repositoryId: string;
  // The packages to publish, which the caller keeps while the dialog closes.
  packages: ReadonlyArray<PackageResponse>;
  // The names of the distributions to choose from.
  distributions: ReadonlyArray<string>;
  // The distribution that the packages are promoted from, on its page: the dialog then speaks of
  // promoting them, and says that they stay there.
  source?: string;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that publishes packages into one of the repository's distributions, or promotes them
// from one distribution into another, which publishes them there too. Once a distribution is chosen,
// it says how many of the packages that one holds already. While the packages are published
// (usePublishPackages), the button shows a spinner, and nothing closes the dialog. Published
// packages close it, with a toast, and so does a package that's gone, since the same packages would
// fail again. Any other failure shows above the field, and the dialog stays; a distribution that's
// gone is no longer chosen. Each time the dialog opens, no distribution is chosen.
export function PublishPackagesDialog({
  repositoryId,
  packages,
  distributions,
  source,
  isOpen,
  onOpenChange,
}: PublishPackagesDialogProps) {
  const { publish, isPending: isPublishing } = usePublishPackages(repositoryId);
  const count = packages.length;

  return (
    <Modal
      title={
        source === undefined
          ? m.packagesPublishTitle({ count })
          : m.packagesPromoteTitle({ count, distribution: source })
      }
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isPublishing}
      isKeyboardDismissDisabled={isPublishing}
      hasCloseButton={!isPublishing}
    >
      {({ close }) => (
        <PublishPackagesForm
          packages={packages}
          distributions={distributions}
          source={source}
          publish={publish}
          isPublishing={isPublishing}
          close={close}
        />
      )}
    </Modal>
  );
}

type PublishPackagesFormProps = Pick<
  PublishPackagesDialogProps,
  "packages" | "distributions" | "source"
> & {
  // Publishes the packages (usePublishPackages), and whether it does so at the moment, which
  // disables Cancel.
  publish: ReturnType<typeof usePublishPackages>["publish"];
  isPublishing: boolean;
  close: () => void;
};

const defaultValues: PublishPackagesFormValues = { distribution: null };

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function PublishPackagesForm({
  packages,
  distributions,
  source,
  publish,
  isPublishing,
  close,
}: PublishPackagesFormProps) {
  // The failure of the last publish, until the next one.
  const [failure, setFailure] = useState<string>();

  const form = useAppForm({
    defaultValues,
    validators: { onChange: publishPackagesFormSchema },
    onSubmit: async ({ value, formApi }) => {
      if (value.distribution === null) {
        return;
      }
      setFailure(undefined);
      const result = await publish(packages, value.distribution);
      if (result.status === "done") {
        close();
      } else if (result.status === "rejected") {
        setFailure(result.message);
        if (result.isDistributionMissing) {
          formApi.resetField("distribution");
        }
      }
    },
  });

  const chosen = useStore(form.store, (state) => state.values.distribution);
  const count = packages.length;
  // Only the packages whose distributions the actor may read count.
  const held =
    chosen === null ? 0 : packages.filter((pkg) => pkg.distributions?.includes(chosen)).length;

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            {failure !== undefined && <Alert>{failure}</Alert>}
            {source !== undefined && (
              <p className={styles.hint}>
                {m.packagesPromoteHint({ count, distribution: source })}
              </p>
            )}
            <form.AppField name="distribution">
              {(field) => (
                <field.Select
                  label={m.packagesPublishDistribution()}
                  placeholder={m.packagesPublishDistributionChoose()}
                  description={held > 0 ? m.packagesPublishHeld({ held, count }) : undefined}
                  items={distributions.map((name) => ({ id: name }))}
                >
                  {({ id }) => <ListBoxItem id={id}>{id}</ListBoxItem>}
                </field.Select>
              )}
            </form.AppField>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isPublishing} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton
            label={source === undefined ? m.packagePublish() : m.packagesPromote()}
          />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
