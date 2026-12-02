import IconKey from "@tabler/icons-react/icons/IconKey";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useDbClient, useLiveQuery } from "@tanstack/react-db";
import { useQueryClient } from "@tanstack/react-query";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { NotFound } from "@/components/errors/not-found.tsx";
import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { Tab, TabList, TabPanel, Tabs } from "@/components/ui/tabs";
import { showToast } from "@/components/ui/toast";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { passwordQueryOptions } from "@/features/identities/api/password-query.ts";
import { APIKeysTab } from "@/features/identities/components/api-keys-tab.tsx";
import { IdentityProperties } from "@/features/identities/components/identity-properties.tsx";
import { PasswordDialog } from "@/features/identities/components/password-dialog.tsx";
import { useAPIKeyPermissions } from "@/features/identities/hooks/use-api-key-permissions.ts";
import { useDeleteIdentities } from "@/features/identities/hooks/use-delete-identities.ts";
import { useIdentityPermissions } from "@/features/identities/hooks/use-identity-permissions.ts";
import { usePasswordPermissions } from "@/features/identities/hooks/use-password-permissions.ts";
import { usePassword } from "@/features/identities/hooks/use-password.ts";
import { useSaveIdentityField } from "@/features/identities/hooks/use-save-identity-field.ts";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { displayNameSchema } from "@/features/identities/utils/identity-schema.ts";
import { clearSessionData } from "@/lib/clear-session-data.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { ExtraIdentityTab } from "@/features/identities/utils/identity-tabs.ts";
import type { PasswordMode } from "@/features/identities/utils/password-schema.ts";
import type { Key } from "react";

const route = getRouteApi("/_authenticated/identities/$id");

// An identity's page, at /identities/<id>: its name as the title and its properties in the
// sidebar, from identitiesCollection, which the route's loader has loaded, with its password where
// the actor may read it. The user edits the
// display name and the username in place, where the actor may update them; each save patches that
// one field. An identity that isn't there, since it doesn't exist or the actor can't read it, is a
// page that doesn't exist. Below the title, the identity's tabs: its API keys, where the actor may
// read or create them (useAPIKeyPermissions), then the extra tabs that the route passes in; the
// selected tab is the URL's ?tab=, and without a visible tab there's no tab bar. The header's ⋯ menu
// deletes the identity, where the actor may (useIdentityPermissions), and resets or changes its
// password, where the actor may (usePasswordPermissions); without a visible item, there's no menu.
// The breadcrumb "Identities" links to the list only where the actor may open it.
export function IdentityPage({ extraTabs = [] }: { extraTabs?: ReadonlyArray<ExtraIdentityTab> }) {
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
  return (
    <IdentityDetails identity={identity} extraTabs={extraTabs} onDeletingChange={setDeleting} />
  );
}

type IdentityDetailsProps = {
  identity: IdentityResponse;
  // The tabs that the route adds after the API keys tab.
  extraTabs: ReadonlyArray<ExtraIdentityTab>;
  // Gets the identity while its delete runs, and undefined once it failed.
  onDeletingChange: (identity: IdentityResponse | undefined) => void;
};

// The page of an identity that's there: its header, title and sidebar. Apart from IdentityPage,
// since the permissions on what the identity owns, which the password needs, are there only for an
// identity that is.
function IdentityDetails({ identity, extraTabs, onDeletingChange }: IdentityDetailsProps) {
  const save = useSaveIdentityField(identity.id);
  const permissions = useIdentityPermissions();
  const passwordPermissions = usePasswordPermissions(identity.id);
  const password = usePassword(identity.id, passwordPermissions.canReadPassword);
  const isSelf = useGetCurrentSession().data?.data.data.identityId === identity.id;

  const name = identityName(identity);
  const { canDelete, canEdit } = permissions.of(identity);
  const { canResetPassword, canChangePassword } = passwordPermissions.of(password);
  // One password item: a reset where allowed, since the API then ignores the current password.
  const passwordMode: PasswordMode | undefined = canResetPassword
    ? "reset"
    : canChangePassword
      ? "change"
      : undefined;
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
                passwordMode={passwordMode}
                isSelf={isSelf}
                onDeletingChange={onDeletingChange}
              />
            ),
            isVisible: canDelete || passwordMode !== undefined,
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
            <InlineTextFieldForm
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
      >
        <IdentityTabs identityId={identity.id} extraTabs={extraTabs} />
      </DetailLayout>
    </>
  );
}

// The tabs of an identity's page: the API keys, where the actor may read or create them, then the
// extra tabs. The URL's ?tab= selects one that's visible; a missing or hidden one selects the first
// visible tab. Without a visible tab, it renders nothing.
function IdentityTabs({
  identityId,
  extraTabs,
}: {
  identityId: string;
  extraTabs: ReadonlyArray<ExtraIdentityTab>;
}) {
  const { tab } = route.useSearch();
  const navigate = route.useNavigate();
  const apiKeyPermissions = useAPIKeyPermissions(identityId);
  const visibleTabs = [
    {
      id: "api-keys",
      label: m.apiKeys(),
      icon: IconKey,
      isVisible: apiKeyPermissions.canView,
      panel: <APIKeysTab identityId={identityId} />,
    },
    ...extraTabs,
  ].filter((candidate) => candidate.isVisible);
  const selected = visibleTabs.find((candidate) => candidate.id === tab) ?? visibleTabs.at(0);

  if (selected === undefined) {
    return undefined;
  }
  const select = (key: Key) => {
    // The id of a visible tab, which the route's schema lists: its ?tab= takes it as it is.
    const next = visibleTabs.find((candidate) => candidate.id === key)?.id as typeof tab;
    void navigate({ search: (previous) => ({ ...previous, tab: next }), replace: true });
  };
  return (
    <Tabs selectedKey={selected.id} onSelectionChange={select}>
      <TabList aria-label={m.identityTabs()}>
        {visibleTabs.map((candidate) => (
          <Tab key={candidate.id} id={candidate.id} icon={candidate.icon}>
            {candidate.label}
          </Tab>
        ))}
      </TabList>
      {visibleTabs.map((candidate) => (
        <TabPanel key={candidate.id} id={candidate.id}>
          {candidate.panel}
        </TabPanel>
      ))}
    </Tabs>
  );
}

type IdentityActionsProps = {
  identity: IdentityResponse;
  // Whether the menu offers Delete.
  canDelete: boolean;
  // How the menu offers to set the password: "Reset password…", "Change password…", or not at all.
  passwordMode: PasswordMode | undefined;
  // Whether the identity is the signed-in one, whom setting the password signs out.
  isSelf: boolean;
  // Gets the identity while its delete runs, and undefined once it failed.
  onDeletingChange: (identity: IdentityResponse | undefined) => void;
};

// The ⋯ menu of an identity's page, with the password's item and Delete, which asks first; without
// a visible item, it renders nothing. Once the API has deleted it, the page goes to the list; if
// the delete fails, which a toast reports, the dialog and the page stay. Once the password dialog
// has set another identity's password, a toast says so and the password refetches; setting the
// signed-in identity's own has ended its session, so the page goes to the sign-in page, which says
// why, and removes what the clients hold of the session (clearSessionData).
function IdentityActions({
  identity,
  canDelete,
  passwordMode,
  isSelf,
  onDeletingChange,
}: IdentityActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const [isPasswordOpen, setPasswordOpen] = useState(false);
  // The mode that the password dialog opened with, which it keeps while it's open, even if the
  // permissions change meanwhile, as after a denied set.
  const [openedPasswordMode, setOpenedPasswordMode] = useState<PasswordMode>("reset");
  const deleteIdentities = useDeleteIdentities();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const dbClient = useDbClient();
  const name = identityName(identity);

  const passwordSet = () => {
    if (isSelf) {
      void navigate({
        to: "/signin",
        search: { notice: "password-changed" },
        replace: true,
      }).then(() => clearSessionData({ queryClient, dbClient }));
      return;
    }
    showToast({
      title:
        openedPasswordMode === "reset"
          ? m.passwordResetDone({ name })
          : m.passwordChangeDone({ name }),
      variant: "success",
    });
    void queryClient.invalidateQueries({ queryKey: passwordQueryOptions(identity.id).queryKey });
  };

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
            id: "password",
            label:
              passwordMode === "change" ? m.identityPasswordChange() : m.identityPasswordReset(),
            icon: IconKey,
            isVisible: passwordMode !== undefined,
            onAction: () => {
              setOpenedPasswordMode(passwordMode ?? "reset");
              setPasswordOpen(true);
            },
          },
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
      <PasswordDialog
        identityId={identity.id}
        name={name}
        mode={openedPasswordMode}
        isSelf={isSelf}
        isOpen={isPasswordOpen}
        onOpenChange={setPasswordOpen}
        onSet={passwordSet}
      />
    </>
  );
}
