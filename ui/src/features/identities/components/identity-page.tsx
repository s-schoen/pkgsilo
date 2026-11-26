import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { IdentityProperties } from "@/features/identities/components/identity-properties.tsx";
import { IdentityTextField } from "@/features/identities/components/identity-text-field.tsx";
import { useDeleteIdentities } from "@/features/identities/hooks/use-delete-identities.ts";
import { useIdentityPermissions } from "@/features/identities/hooks/use-identity-permissions.ts";
import { usePasswordPermissions } from "@/features/identities/hooks/use-password-permissions.ts";
import { usePassword } from "@/features/identities/hooks/use-password.ts";
import { useSaveIdentityField } from "@/features/identities/hooks/use-save-identity-field.ts";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { displayNameSchema } from "@/features/identities/utils/identity-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

const route = getRouteApi("/_authenticated/identities/$id");

// An identity's page, at /identities/<id>: its name as the title and its properties in the
// sidebar, from identitiesCollection, which the route's loader has loaded, with its password where
// the actor may read it. The user edits the
// display name and the username in place, where the actor may update them; each save patches that
// one field. An identity that isn't there, since it doesn't exist or the actor can't read it, is a
// page that doesn't exist. The header's ⋯ menu deletes the identity, where the actor may
// (useIdentityPermissions); without a visible item, there's no menu. The breadcrumb "Identities"
// links to the list only where the actor may open it.
export function IdentityPage() {
  const { id } = route.useParams();
  const { data: live } = useLiveQuery((q) =>
    q
      .from({ identity: identitiesCollection })
      .where(({ identity: row }) => eq(row.id, id))
      .findOne(),
  );
  // The identity that's being deleted: the collection drops it at once, but the page shows it
  // until the API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<IdentityResponse>();
  const identity = live ?? deleting;

  if (identity === undefined) {
    return <NotFound />;
  }
  return <IdentityDetails identity={identity} onDeletingChange={setDeleting} />;
}

type IdentityDetailsProps = {
  identity: IdentityResponse;
  // Gets the identity while its delete runs, and undefined once it failed.
  onDeletingChange: (identity: IdentityResponse | undefined) => void;
};

// The page of an identity that's there: its header, title and sidebar. Apart from IdentityPage,
// since the permissions on what the identity owns, which the password needs, are there only for an
// identity that is.
function IdentityDetails({ identity, onDeletingChange }: IdentityDetailsProps) {
  const save = useSaveIdentityField(identity.id);
  const permissions = useIdentityPermissions();
  const { canReadPassword } = usePasswordPermissions(identity.id);
  const password = usePassword(identity.id, canReadPassword);

  const name = identityName(identity);
  const { canDelete, canEdit } = permissions.of(identity);
  return (
    <>
      <PageHeader
        breadcrumbs={[
          { label: m.identities(), href: permissions.canList ? "/identities" : undefined },
          { label: name },
        ]}
        actions={[
          {
            id: "menu",
            element: (
              <IdentityActions
                identity={identity}
                canDelete={canDelete}
                onDeletingChange={onDeletingChange}
              />
            ),
            isVisible: canDelete,
          },
        ]}
      />
      <DetailLayout
        title={
          // Without a readable display name, the title falls back to the username or the id,
          // which isn't the display name to edit.
          identity.displayName === undefined ? (
            <h1>{name}</h1>
          ) : (
            <IdentityTextField
              value={identity.displayName}
              schema={displayNameSchema}
              label={m.identityDisplayName()}
              placeholder={m.identityDisplayName()}
              variant="title"
              isReadOnly={!canEdit.displayName}
              onSave={async (value) => save("displayName", value)}
            />
          )
        }
        sidebar={
          <IdentityProperties
            identity={identity}
            canEditUsername={canEdit.username}
            password={password}
            onSaveUsername={async (value) => save("username", value)}
          />
        }
      />
    </>
  );
}

type IdentityActionsProps = {
  identity: IdentityResponse;
  // Whether the menu offers Delete.
  canDelete: boolean;
  // Gets the identity while its delete runs, and undefined once it failed.
  onDeletingChange: (identity: IdentityResponse | undefined) => void;
};

// The ⋯ menu of an identity's page, with Delete, which asks first; without a visible item, it
// renders nothing. Once the API has deleted it, the
// page goes to the list; if the delete fails, which a toast reports, the dialog and the page stay.
function IdentityActions({ identity, canDelete, onDeletingChange }: IdentityActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const deleteIdentities = useDeleteIdentities();
  const navigate = useNavigate();
  const name = identityName(identity);

  const confirmDelete = async () => {
    onDeletingChange(identity);
    const { deleted } = await deleteIdentities([identity]);
    if (deleted === 0) {
      onDeletingChange(undefined);
      throw new Error("the identity wasn't deleted");
    }
    await navigate({ to: "/identities" });
  };

  return (
    <>
      <ActionMenu
        aria-label={m.identityActions()}
        items={[
          {
            id: "delete",
            label: m.identityDelete(),
            icon: IconTrash,
            variant: "danger",
            isVisible: canDelete,
            onAction: () => {
              setDeleteOpen(true);
            },
          },
        ]}
      />
      <ConfirmDialog
        isOpen={isDeleteOpen}
        onOpenChange={setDeleteOpen}
        title={m.identityDeleteTitle({ name })}
        description={m.identityDeleteDescription()}
        confirmLabel={m.identityDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
