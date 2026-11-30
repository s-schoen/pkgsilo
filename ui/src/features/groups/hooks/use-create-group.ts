import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { isGroupNameTaken } from "@/features/groups/utils/api-problem.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { CreateGroupRequest } from "@/api/gen/client/model/createGroupRequest.ts";
import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { InsertGroupMetadata } from "@/features/groups/api/groups-collection.ts";

// The outcome of a create: the created group, with the API's id; a taken name, for the form to show
// on its field; or another failure, which a toast has shown already.
export type CreateGroupResult =
  | { status: "created"; group: GroupResponse }
  | { status: "name-taken" }
  | { status: "failed" };

// Creates a group, for the create page: it inserts it into groupsCollection, which sends it to the
// API, and resolves once the API has answered. A failure other than a taken name, a denied one
// (403) too, shows a toast.
export function useCreateGroup() {
  const collection = useDbClient().collection(groupsCollection);

  return useCallback(
    async (request: CreateGroupRequest): Promise<CreateGroupResult> => {
      let created: GroupResponse | undefined;
      const metadata: InsertGroupMetadata = {
        onCreated: (group) => {
          created = group;
        },
      };
      try {
        // The API gives the group its id, which replaces this one once it has answered.
        await collection
          .insert({ id: crypto.randomUUID(), ...request }, { metadata })
          .when("settled");
      } catch (error) {
        if (isGroupNameTaken(error)) {
          return { status: "name-taken" };
        }
        showToast({
          title:
            apiProblem(error).status === 403 ? m.groupCreateForbidden() : m.groupCreateFailed(),
          variant: "danger",
        });
        return { status: "failed" };
      }
      if (created === undefined) {
        throw new Error("the groups collection didn't report the created group");
      }
      return { status: "created", group: created };
    },
    [collection],
  );
}
