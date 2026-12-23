import IconKey from "@tabler/icons-react/icons/IconKey";
import IconTrash from "@tabler/icons-react/icons/IconTrash";
import IconUserCheck from "@tabler/icons-react/icons/IconUserCheck";
import IconUserOff from "@tabler/icons-react/icons/IconUserOff";
import { useDbClient } from "@tanstack/react-db";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { showToast } from "@/components/ui/toast";
import { passwordQueryOptions } from "@/features/identities/api/password-query.ts";
import { sessionsQueryKey } from "@/features/identities/api/sessions-collection.ts";
import { PasswordDialog } from "@/features/identities/components/password-dialog.tsx";
import { useDeleteIdentities } from "@/features/identities/hooks/use-delete-identities.ts";
import { useSetIdentityDisabled } from "@/features/identities/hooks/use-set-identity-disabled.ts";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { clearSessionData } from "@/lib/clear-session-data.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { PasswordMode } from "@/features/identities/utils/password-schema.ts";

type IdentityActionsProps = {
  identity: IdentityResponse;
  // Whether the menu offers Delete, Disable and Enable.
  canDelete: boolean;
  canDisable: boolean;
  canEnable: boolean;
  // How the menu offers to set the password: "Reset password…", "Change password…", or not at all.
  passwordMode: PasswordMode | undefined;
  // Whether the identity is the signed-in one, whom setting the password signs out.
  isSelf: boolean;
  // Gets the identity while its delete runs, and undefined once it failed.
  onDeletingChange: (identity: IdentityResponse | undefined) => void;
};

// The ⋯ menu of an identity's page, with the password's item, Disable, which asks first, or
// Enable, which acts at once, and Delete, which asks first; without a visible item, it renders
// nothing. If disabling fails, which a toast reports, its dialog stays. Once the API has deleted it, the page goes to the list; if
// the delete fails, which a toast reports, the dialog and the page stay. Once the password dialog
// has set another identity's password, a toast says so and the password refetches, as do
// the sessions, which it has ended; setting the
// signed-in identity's own has ended its session, so the page goes to the sign-in page, which says
// why, and removes what the clients hold of the session (clearSessionData).
export function IdentityActions({
  identity,
  canDelete,
  canDisable,
  canEnable,
  passwordMode,
  isSelf,
  onDeletingChange,
}: IdentityActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const [isDisableOpen, setDisableOpen] = useState(false);
  const [isPasswordOpen, setPasswordOpen] = useState(false);
  // The mode that the password dialog opened with, which it keeps while it's open, even if the
  // permissions change meanwhile, as after a denied set.
  const [openedPasswordMode, setOpenedPasswordMode] = useState<PasswordMode>("reset");
  const deleteIdentities = useDeleteIdentities();
  const setIdentityDisabled = useSetIdentityDisabled();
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
    void queryClient.invalidateQueries({ queryKey: sessionsQueryKey(identity.id) });
  };

  const confirmDisable = async () => {
    if (!(await setIdentityDisabled(identity, true))) {
      throw new Error("the identity wasn't disabled");
    }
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
            id: "disable",
            label: m.identityDisable(),
            icon: IconUserOff,
            isVisible: canDisable,
            onAction: () => {
              setDisableOpen(true);
            },
          },
          {
            id: "enable",
            label: m.identityEnable(),
            icon: IconUserCheck,
            isVisible: canEnable,
            onAction: () => {
              void setIdentityDisabled(identity, false);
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
        isOpen={isDisableOpen}
        onOpenChange={setDisableOpen}
        title={m.identityDisableTitle({ name })}
        description={m.identityDisableDescription()}
        confirmLabel={m.identityDisableConfirm()}
        onConfirm={confirmDisable}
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
