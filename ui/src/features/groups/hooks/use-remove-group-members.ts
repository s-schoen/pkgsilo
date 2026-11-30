import { useDbClient } from "@tanstack/react-db";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { showToast } from "@/components/ui/toast";
import {
  groupMembersCollection,
  memberKey,
} from "@/features/groups/api/group-members-collection.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";
import { m } from "@/paraglide/messages.js";

import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";

// Removes members from the group groupId, for its page's members tab: it removes each one from
// groupMembersCollection in a transaction of its own, which removes it at once and sends the
// removal to the API, and resolves once the API has answered for every one. A failed removal, a
// denied one (403) too, puts that member back alone. A toast reports the outcome: the removed member
// by its name (nameOf) or the count of them, "Removed n of m" when some failed, or the failure when
// none was removed. Removing the signed-in identity changes what it may do, so its permissions
// refetch.
export function useRemoveGroupMembers(groupId: string, nameOf: (member: MemberResponse) => string) {
  const collection = useDbClient().collection(groupMembersCollection(groupId));
  const queryClient = useQueryClient();
  const currentId = useGetCurrentSession().data?.data.data.identityId;

  return useCallback(
    async (members: Array<MemberResponse>) => {
      const results = await Promise.allSettled(
        members.map(async (member) => collection.delete(memberKey(member)).when("settled")),
      );
      const isSelfRemoved = members.some(
        (member, index) => memberKey(member) === currentId && results[index].status === "fulfilled",
      );
      if (isSelfRemoved) {
        void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix });
      }
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = members.length;
      const removed = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.groupMemberRemoved({ name: nameOf(members[0]) })
              : m.groupMembersRemoved({ count }),
          variant: "success",
        });
      } else if (removed > 0) {
        showToast({ title: m.groupMembersRemovedPartly({ removed, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.groupMembersRemoveForbidden({ count })
            : m.groupMembersRemoveFailed({ count }),
          variant: "danger",
        });
      }
    },
    [collection, queryClient, currentId, nameOf],
  );
}
