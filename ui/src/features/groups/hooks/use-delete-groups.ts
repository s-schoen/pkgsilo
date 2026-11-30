import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { groupName } from "@/features/groups/utils/group-name.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

// The outcome of a delete: how many of the groups the API deleted, of how many.
export type DeleteGroupsResult = { deleted: number; count: number };

// Deletes groups, for the list and a group's page: it deletes each one from groupsCollection in a
// transaction of its own, which removes it at once and sends the delete to the API, and resolves
// once the API has answered for every one. A failed delete, a denied one (403) too, rolls that group
// back alone. A toast reports the outcome: the deleted one by its name or the count of them,
// "Deleted n of m" when some failed, or the failure when none was deleted.
export function useDeleteGroups() {
  const collection = useDbClient().collection(groupsCollection);

  return useCallback(
    async (groups: Array<GroupResponse>): Promise<DeleteGroupsResult> => {
      const results = await Promise.allSettled(
        groups.map(async ({ id }) => collection.delete(id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = groups.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.groupDeleted({ name: groupName(groups[0]) })
              : m.groupsDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({ title: m.groupsDeletedPartly({ deleted, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden ? m.groupsDeleteForbidden({ count }) : m.groupsDeleteFailed({ count }),
          variant: "danger",
        });
      }
      return { deleted, count };
    },
    [collection],
  );
}
