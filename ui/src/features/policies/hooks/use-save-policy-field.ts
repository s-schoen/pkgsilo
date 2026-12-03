import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { apiProblem, problemTypes } from "@/features/identities/utils/api-problem.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import {
  invalidPolicyReason,
  invalidSourceMessage,
  isPolicyNameTaken,
} from "@/features/policies/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

// The fields of a policy that its page edits: the name in place, the source in its editor.
export type PolicyField = "name" | "source";

// The message for a value of each field that the API rejects as a body (422 invalid-body).
const invalidMessages: Record<PolicyField, () => string> = {
  name: m.policyNameInvalid,
  source: m.policySourceInvalid,
};

// The message for each field when the API rejects the source that results from the patch as an
// invalid policy (422 invalid-policy), with the API's reason where it gives one. The API checks the
// stored source on a rename too, so a rename fails while the stored source is invalid, as after a
// group that it names was deleted: the name's message says to fix the source first.
const invalidPolicyMessages: Record<PolicyField, (reason: string) => string> = {
  name: (reason) =>
    reason === "" ? m.policyNameSourceInvalid() : m.policyNameSourceInvalidReason({ reason }),
  source: invalidSourceMessage,
};

// Saves one field of the policy with this id, for its page's InlineTextFieldForm and source
// editor: it changes the field in policiesCollection, which shows the change at once, the list
// too, and patches only that field. A taken name, a value that the API rejects as a body (422) or
// a source that isn't a valid policy (422 invalid-policy, with the server's reason) rejects with
// InlineEditError, which keeps the field in edit mode and shows the message on it; any other
// failure, a denied change (403) too, shows a toast and rejects, as the collection's change rolls
// back. A denied change refreshes the permissions and the policies by itself
// (invalidateOnForbidden).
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
        const reason = invalidPolicyReason(error);
        if (reason !== undefined) {
          throw new InlineEditError(invalidPolicyMessages[field](reason), { cause: error });
        }
        if (status === 422 && info?.type === problemTypes.invalidBody) {
          throw new InlineEditError(invalidMessages[field](), { cause: error });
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
