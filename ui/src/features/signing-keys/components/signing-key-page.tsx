import IconCalendarTime from "@tabler/icons-react/icons/IconCalendarTime";
import IconDownload from "@tabler/icons-react/icons/IconDownload";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { DescriptionSection } from "@/components/description/description-section.tsx";
import { NotFound } from "@/components/errors/not-found.tsx";
import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { ChangeSigningKeyExpiryDialog } from "@/features/signing-keys/components/change-signing-key-expiry-dialog.tsx";
import { SigningKeyMaterial } from "@/features/signing-keys/components/signing-key-material.tsx";
import { SigningKeyProperties } from "@/features/signing-keys/components/signing-key-properties.tsx";
import { useDeleteSigningKey } from "@/features/signing-keys/hooks/use-delete-signing-key.ts";
import { useExportSigningKey } from "@/features/signing-keys/hooks/use-export-signing-key.ts";
import { useSaveSigningKeyField } from "@/features/signing-keys/hooks/use-save-signing-key-field.ts";
import { useSigningKeyPermissions } from "@/features/signing-keys/hooks/use-signing-key-permissions.ts";
import { signingKeyName } from "@/features/signing-keys/utils/signing-key-format.ts";
import {
  signingKeyDescriptionSchema,
  signingKeyNameSchema,
} from "@/features/signing-keys/utils/signing-key-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

import styles from "@/features/signing-keys/components/signing-key-page.module.css";

const route = getRouteApi("/_authenticated/signing-keys/$id");

// A signing key's page, at /signing-keys/<id>: its name as the title, its description and key
// material below it, and its properties in the sidebar, from signingKeysCollection, which the
// route's loader has loaded. The user edits the name in place and the description in its editor,
// where the actor may update them. A key that isn't there, since it doesn't exist or the actor
// can't read it, is a page that doesn't exist. The header has Export, which downloads the private
// key after a warning, and a ⋯ menu that changes the expiry and deletes the key, each where the
// actor may (useSigningKeyPermissions); without any, there's neither. The breadcrumb
// "Signing keys" links to the list only where the actor may open it.
export function SigningKeyPage() {
  const { id } = route.useParams();
  const { data: live } = useLiveQuery((q) =>
    q
      .from({ key: signingKeysCollection })
      .where(({ key: row }) => eq(row.id, id))
      .findOne(),
  );
  // The key that's being deleted: the collection drops it at once, but the page shows it until the
  // API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<SigningKeyResponse>();
  const signingKey = live ?? deleting;

  if (signingKey === undefined) {
    return <NotFound />;
  }
  return <SigningKeyDetails signingKey={signingKey} onDeletingChange={setDeleting} />;
}

type SigningKeyDetailsProps = {
  signingKey: SigningKeyResponse;
  // Gets the key while its delete runs, and undefined once it failed.
  onDeletingChange: (signingKey: SigningKeyResponse | undefined) => void;
};

// Which of the page's dialogs is open, if any.
type OpenDialog = "export" | "expiry" | "delete" | undefined;

// The page of a key that's there: its header, title, description, key material and sidebar.
function SigningKeyDetails({ signingKey, onDeletingChange }: SigningKeyDetailsProps) {
  const save = useSaveSigningKeyField(signingKey.id);
  const exportKey = useExportSigningKey();
  const deleteKey = useDeleteSigningKey();
  const navigate = useNavigate();
  const permissions = useSigningKeyPermissions();
  const { canDelete, canEdit, canExport } = permissions.of(signingKey);
  // The dialog starts from the current expiry, so it needs to read it.
  const canChangeExpiry = canEdit.expiresAt && signingKey.expiresAt !== undefined;
  const [openDialog, setOpenDialog] = useState<OpenDialog>();
  const name = signingKeyName(signingKey);

  const closeOn = (isOpen: boolean) => {
    if (!isOpen) {
      setOpenDialog(undefined);
    }
  };

  const confirmDelete = async () => {
    onDeletingChange(signingKey);
    if (!(await deleteKey(signingKey))) {
      onDeletingChange(undefined);
      throw new Error("the signing key wasn't deleted");
    }
    await navigate({ to: "/signing-keys" });
  };

  return (
    <>
      <PageHeader
        breadcrumbs={[
          { label: m.signingKeys(), href: permissions.canList ? "/signing-keys" : undefined },
          { label: name },
        ]}
        actions={[
          {
            id: "export",
            element: (
              <Button
                variant="secondary"
                icon={IconDownload}
                onPress={() => {
                  setOpenDialog("export");
                }}
              >
                {m.signingKeyExport()}
              </Button>
            ),
            isVisible: canExport,
          },
          {
            id: "menu",
            element: (
              <ActionMenu
                aria-label={m.signingKeyActions()}
                items={[
                  {
                    id: "expiry",
                    label: m.signingKeyChangeExpiry(),
                    icon: IconCalendarTime,
                    isVisible: canChangeExpiry,
                    onAction: () => {
                      setOpenDialog("expiry");
                    },
                  },
                  {
                    id: "delete",
                    label: m.signingKeyDelete(),
                    icon: IconTrash,
                    variant: "danger",
                    isVisible: canDelete,
                    onAction: () => {
                      setOpenDialog("delete");
                    },
                  },
                ]}
              />
            ),
            isVisible: canChangeExpiry || canDelete,
          },
        ]}
      />
      <DetailLayout
        title={
          // Without a readable name, the title falls back to the id, which isn't a name to edit.
          signingKey.name === undefined ? (
            <h1>{name}</h1>
          ) : (
            <InlineTextFieldForm
              value={signingKey.name}
              schema={signingKeyNameSchema}
              label={m.signingKeyName()}
              placeholder={m.signingKeyName()}
              variant="title"
              isReadOnly={!canEdit.name}
              onSave={async (value) => save("name", value)}
            />
          )
        }
        sidebar={<SigningKeyProperties signingKey={signingKey} />}
      >
        <div className={styles.body}>
          {signingKey.description !== undefined && (
            <DescriptionSection
              description={signingKey.description}
              schema={signingKeyDescriptionSchema}
              canEdit={canEdit.description}
              onSave={async (value) => save("description", value)}
            />
          )}
          <SigningKeyMaterial signingKey={signingKey} />
        </div>
      </DetailLayout>
      {canExport && (
        <ConfirmDialog
          isOpen={openDialog === "export"}
          onOpenChange={closeOn}
          title={m.signingKeyExportTitle({ name })}
          description={m.signingKeyExportDescription()}
          confirmLabel={m.signingKeyExportSubmit()}
          onConfirm={async () => exportKey(signingKey)}
        />
      )}
      {canChangeExpiry && (
        <ChangeSigningKeyExpiryDialog
          name={name}
          expiresAt={signingKey.expiresAt ?? null}
          onSave={async (expiresAt) => save("expiresAt", expiresAt)}
          isOpen={openDialog === "expiry"}
          onOpenChange={closeOn}
        />
      )}
      {canDelete && (
        <ConfirmDialog
          isOpen={openDialog === "delete"}
          onOpenChange={closeOn}
          title={m.signingKeyDeleteTitle({ name })}
          description={m.signingKeyDeleteDescription()}
          confirmLabel={m.signingKeyDelete()}
          onConfirm={confirmDelete}
        />
      )}
    </>
  );
}
