import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { apiProblem, problemTypes } from "@/features/identities/utils/api-problem.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { isPolicyNameTaken } from "@/features/policies/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

// The fields of a policy that its page edits in place.
export type PolicyField = "name";

// Saves one field of the policy with this id, for its page's InlineTextFieldForm: it changes the
// field in policiesCollection, which shows the change at once, the list too, and patches only that
// field. A taken name or a name that the API rejects as a body (422) rejects with InlineEditError,
// which keeps the field in edit mode and shows the message on it; any other failure, a denied
// change (403) too, shows a toast and rejects, so that the field reverts, as the collection's
// change does.
export function useSavePolicyField(id: string) {
  const collection = useDbClient().collection(policiesCollection);

  return useCallback(
    async (field: PolicyField, value: string) => {
      const transaction = collection.update(id, (draft) => {
        draft[field] = value;
      });
      try {
        await transaction.when("settled");
      } catch (error) {
        const { status, info } = apiProblem(error);
        if (isPolicyNameTaken(error)) {
          throw new InlineEditError(m.policyNameTaken(), { cause: error });
        }
        if (status === 422 && info?.type === problemTypes.invalidBody) {
          throw new InlineEditError(m.policyNameInvalid(), { cause: error });
        }
        showToast({
          title: status === 403 ? m.policySaveForbidden() : m.policySaveFailed(),
          variant: "danger",
        });
        throw error;
      }
    },
    [collection, id],
  );
}
