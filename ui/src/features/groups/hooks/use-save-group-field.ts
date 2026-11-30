import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { isGroupNameTaken } from "@/features/groups/utils/api-problem.ts";
import { apiProblem, problemTypes } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

// The fields of a group that its page edits in place.
export type GroupField = "name";

// Saves one field of the group with this id, for its page's InlineTextFieldForms: it changes the
// field in groupsCollection, which shows the change at once, the list too, and patches only that
// field. A taken name or a value that the API rejects (422) rejects with InlineEditError, which
// keeps the field in edit mode and shows the message on it; any other failure, a denied change
// (403) too, shows a toast and rejects, so that the field reverts, as the collection's change does.
export function useSaveGroupField(id: string) {
  const collection = useDbClient().collection(groupsCollection);

  return useCallback(
    async (field: GroupField, value: string) => {
      const transaction = collection.update(id, (draft) => {
        draft[field] = value;
      });
      try {
        await transaction.when("settled");
      } catch (error) {
        const { status, info } = apiProblem(error);
        if (isGroupNameTaken(error)) {
          throw new InlineEditError(m.groupNameTaken(), { cause: error });
        }
        if (status === 422 && info?.type === problemTypes.invalidBody) {
          throw new InlineEditError(m.groupNameInvalid(), { cause: error });
        }
        showToast({
          title: status === 403 ? m.groupSaveForbidden() : m.groupSaveFailed(),
          variant: "danger",
        });
        throw error;
      }
    },
    [collection, id],
  );
}
