import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useSetPassword as useSetPasswordMutation } from "@/api/gen/client/passwords/passwords.ts";
import { showToast } from "@/components/ui/toast";
import { refreshPasswordPermissions } from "@/features/identities/api/password-query.ts";
import { apiProblem, isCurrentPasswordRejected } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { SetPasswordRequest } from "@/api/gen/client/model/setPasswordRequest.ts";

// The outcome of setting a password: set; a current password that the API rejected, for the form to
// show on its field, which only a request with one gets; or another failure, which a toast has
// shown already.
export type SetPasswordResult = "set" | "current-password-rejected" | "failed";

// Sets the password of the identity identityId (PUT /identities/{id}/password), for the password
// dialog, and resolves once the API has answered. A denied one (403) shows a toast, and refreshes
// the permissions (invalidateOnForbidden); a 401 shows none, since it leads to the sign-in page
// (redirectOnUnauthorized); any other failure but a rejected current password shows a toast too.
// A request without the current password, a reset, that the API answers as a change without it,
// since the actor may only change the password, shows a toast too, and refreshes the permissions
// that offered the reset (refreshPasswordPermissions), which a 403 would have refreshed. A set
// password is neither refetched nor ends the session here: setting it has ended the identity's
// sessions, maybe the actor's own, and the caller knows which. isPending tells whether a request runs.
export function useSetPassword(identityId: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useSetPasswordMutation();

  const setPassword = useCallback(
    async (request: SetPasswordRequest): Promise<SetPasswordResult> => {
      try {
        await mutateAsync({ identityID: identityId, data: request });
        return "set";
      } catch (error) {
        if (isCurrentPasswordRejected(error)) {
          if (typeof request.currentPassword === "string") {
            return "current-password-rejected";
          }
          showToast({ title: m.passwordResetForbidden(), variant: "danger" });
          void refreshPasswordPermissions(queryClient, identityId);
          return "failed";
        }
        const { status } = apiProblem(error);
        if (status !== 401) {
          showToast({
            title: status === 403 ? m.passwordSetForbidden() : m.passwordSetFailed(),
            variant: "danger",
          });
        }
        return "failed";
      }
    },
    [identityId, mutateAsync, queryClient],
  );
  return { setPassword, isPending };
}
