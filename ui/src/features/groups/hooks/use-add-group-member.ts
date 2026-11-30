import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import {
  getListGroupMembersQueryKey,
  useAddGroupMember as useAddGroupMemberMutation,
} from "@/api/gen/client/groups/groups.ts";
import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { showToast } from "@/components/ui/toast";
import { identityGroupsQueryKey } from "@/features/groups/api/groups-collection.ts";
import { apiProblem, isIdentityNotFound } from "@/features/identities/utils/api-problem.ts";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

// The outcome of an add: added, which a toast has said; an identity that the API doesn't know or
// that the actor can't read (404 identity-not-found), for the form to show on its field; or another
// failure, which a toast has shown already.
export type AddGroupMemberResult =
  | { status: "added" }
  | { status: "notFound" }
  | { status: "failed" };

// Adds an identity to the group groupId (PUT /groups/{id}/members/{identityId}), for the add member
// dialog: add resolves once the API has answered, and isPending tells whether an add runs. Once
// added, a toast says so, and the group's members (groupMembersCollection, whose query key is the
// list's) and the identity's groups load again where they show; adding the signed-in identity
// changes what it may do, so its permissions refetch too. A denied add (403) shows a toast, and
// refreshes the permissions (invalidateOnForbidden); a 401 shows none, since it leads to the sign-in
// page (redirectOnUnauthorized); any other failure but a missing identity shows a toast too.
export function useAddGroupMember(groupId: string) {
  const queryClient = useQueryClient();
  const currentId = useGetCurrentSession().data?.data.data.identityId;
  const { mutateAsync, isPending } = useAddGroupMemberMutation();

  const add = useCallback(
    async (identity: IdentityResponse): Promise<AddGroupMemberResult> => {
      try {
        await mutateAsync({ id: groupId, identityID: identity.id });
      } catch (error) {
        if (isIdentityNotFound(error)) {
          return { status: "notFound" };
        }
        const { status } = apiProblem(error);
        if (status !== 401) {
          showToast({
            title: status === 403 ? m.groupMemberAddForbidden() : m.groupMemberAddFailed(),
            variant: "danger",
          });
        }
        return { status: "failed" };
      }
      void queryClient.invalidateQueries({ queryKey: getListGroupMembersQueryKey(groupId) });
      void queryClient.invalidateQueries({ queryKey: identityGroupsQueryKey(identity.id) });
      if (identity.id === currentId) {
        void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix });
      }
      showToast({
        title: m.groupMemberAdded({ name: identityName(identity) }),
        variant: "success",
      });
      return { status: "added" };
    },
    [groupId, mutateAsync, queryClient, currentId],
  );
  return { add, isPending };
}
