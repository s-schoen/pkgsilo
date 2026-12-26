import { useLiveQuery } from "@tanstack/react-db";
import { useState } from "react";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { useUploadPackage } from "@/features/packages/hooks/use-upload-package.ts";
import {
  packageFileTypes,
  uploadPackageFormSchema,
} from "@/features/packages/utils/upload-package-schema.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { UploadPackageFormValues } from "@/features/packages/utils/upload-package-schema.ts";

import styles from "@/features/packages/components/upload-package-dialog.module.css";

type UploadPackageDialogProps = {
  // The repository that the package goes into.
  repositoryId: string;
  // The repository's format, whose extension the file picker offers; both where the actor can't
  // read it.
  format: RepositoryResponseFormat | undefined;
  // Whether the actor may read the repository's distributions, which the dialog offers to publish
  // into: without, it offers none.
  canReadDistributions: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that uploads a package: a file of the repository's format and the distributions to
// publish it into, from repositoryDistributionsCollection, which the route's loader has loaded
// where the actor may read them; without any, the choice hides. Upload sends the file
// (useUploadPackage), which takes as long as the file is large: meanwhile its button shows a
// spinner, and nothing closes the dialog, Cancel neither, since the package would then come once
// the dialog has gone. An upload that the API takes closes the dialog, and a toast says whether the
// package is new or was there already. A failure keeps the input: an existing package with other
// bytes, a file too large or one that isn't a package show on the file, a distribution that's gone
// or wouldn't keep the version on the distributions, or above the fields once none is left to
// check, and a denied upload or any other failure above the fields. Another file clears the error
// on the distributions, so that a higher version can be uploaded into the same ones. The distributions load again without the one that's gone, and an
// upload sends only the checked ones that are still listed, since a box that went can't be
// unchecked. Each time the dialog opens, it starts with an empty form.
export function UploadPackageDialog({
  repositoryId,
  format,
  canReadDistributions,
  isOpen,
  onOpenChange,
}: UploadPackageDialogProps) {
  const { upload, isPending: isUploading } = useUploadPackage(repositoryId);

  return (
    <Modal
      title={m.packageUpload()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isUploading}
      isKeyboardDismissDisabled={isUploading}
      hasCloseButton={!isUploading}
    >
      {({ close }) => (
        <UploadPackageForm
          repositoryId={repositoryId}
          format={format}
          canReadDistributions={canReadDistributions}
          upload={upload}
          isUploading={isUploading}
          close={close}
        />
      )}
    </Modal>
  );
}

type UploadPackageFormProps = Pick<
  UploadPackageDialogProps,
  "repositoryId" | "format" | "canReadDistributions"
> & {
  // Uploads the package (useUploadPackage), and whether it does so at the moment, which disables
  // Cancel.
  upload: ReturnType<typeof useUploadPackage>["upload"];
  isUploading: boolean;
  close: () => void;
};

const defaultValues: UploadPackageFormValues = { file: null, distributions: [] };

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function UploadPackageForm({
  repositoryId,
  format,
  canReadDistributions,
  upload,
  isUploading,
  close,
}: UploadPackageFormProps) {
  // The failure that no field explains, until the next upload.
  const [failure, setFailure] = useState<string>();
  // The failure about the distributions, until the next upload, which shows above the fields once
  // no distribution is left to check, and the field with its error has gone.
  const [distributionsFailure, setDistributionsFailure] = useState<string>();
  const { data: distributions = [] } = useLiveQuery((q) =>
    canReadDistributions
      ? q.from({ distribution: repositoryDistributionsCollection(repositoryId) })
      : undefined,
  );
  const distributionItems = distributions.map((distribution) => {
    const name = distributionKey(distribution);
    return { id: name, label: name };
  });

  const form = useAppForm({
    defaultValues,
    validators: { onChange: uploadPackageFormSchema },
    onSubmit: async ({ value, formApi }) => {
      if (value.file === null) {
        return;
      }
      setFailure(undefined);
      setDistributionsFailure(undefined);
      // A checked distribution that has gone since lost its box, and can't be unchecked.
      const listed = new Set(distributionItems.map(({ id }) => id));
      const result = await upload(
        value.file,
        value.distributions.filter((name) => listed.has(name)),
      );
      if (result.status === "uploaded") {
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
      if (result.field === "distributions") {
        setDistributionsFailure(result.message);
      }
      // The field's next valid change clears it.
      formApi.setErrorMap({
        onSubmit: {
          fields:
            result.field === "file" ? { file: result.message } : { distributions: result.message },
        },
      });
    },
  });

  const alert = failure ?? (distributionItems.length === 0 ? distributionsFailure : undefined);

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            {alert !== undefined && <Alert>{alert}</Alert>}
            <form.AppField
              name="file"
              listeners={{
                // Another file may be a version that the distributions keep, and their error would
                // keep the form from submitting it. Without any to check, the field has no meta.
                onChange: () => {
                  if (form.getFieldMeta("distributions") === undefined) {
                    return;
                  }
                  form.setFieldMeta("distributions", (meta) => ({
                    ...meta,
                    errorMap: { ...meta.errorMap, onSubmit: undefined },
                  }));
                },
              }}
            >
              {(field) => (
                <field.FileField
                  label={m.packageUploadFile()}
                  description={
                    format === undefined
                      ? m.packageUploadFileHintAny()
                      : m.packageUploadFileHint({ extension: `.${format}` })
                  }
                  acceptedFileTypes={packageFileTypes(format)}
                />
              )}
            </form.AppField>
            {distributionItems.length > 0 && (
              <form.AppField name="distributions">
                {(field) => (
                  <field.CheckboxGroup
                    label={m.packageUploadDistributions()}
                    description={m.packageUploadDistributionsHint()}
                    items={distributionItems}
                  />
                )}
              </form.AppField>
            )}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isUploading} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.packageUploadSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
