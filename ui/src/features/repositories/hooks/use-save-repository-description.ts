import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { apiProblem, problemTypes } from "@/features/identities/utils/api-problem.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { m } from "@/paraglide/messages.js";

// Saves the description of the repository with this id, the only field that can change, for its
// page's editor: it changes the description in repositoriesCollection, which shows the change at
// once, the list too, and patches only that field. A value that the API rejects (422) rejects with
// InlineEditError, which keeps the editor open and shows the message on it; any other failure, a
// denied change (403) too, shows a toast and rejects, as the collection's change rolls back. A
// denied change refreshes the permissions and the repositories by itself (invalidateOnForbidden).
export function useSaveRepositoryDescription(id: string) {
  const collection = useDbClient().collection(repositoriesCollection);

  return useCallback(
    async (description: string) => {
      const transaction = collection.update(id, (draft) => {
        draft.description = description;
      });
      try {
        await transaction.when("settled");
      } catch (error) {
        const { status, info } = apiProblem(error);
        if (status === 422 && info?.type === problemTypes.invalidBody) {
          throw new InlineEditError(m.repositoryDescriptionInvalid(), { cause: error });
        }
        showToast({
          title: status === 403 ? m.repositorySaveForbidden() : m.repositorySaveFailed(),
          variant: "danger",
        });
        throw error;
      }
    },
    [collection, id],
  );
}
