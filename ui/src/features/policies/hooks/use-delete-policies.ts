import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { policyName } from "@/features/policies/utils/policy-name.ts";
import { m } from "@/paraglide/messages.js";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

// The outcome of a delete: how many of the policies the API deleted, of how many.
export type DeletePoliciesResult = { deleted: number; count: number };

// Deletes policies, for the list and a policy's page: it deletes each one from policiesCollection in
// a transaction of its own, which removes it at once and sends the delete to the API, and resolves
// once the API has answered for every one. A failed delete, a denied one (403) too, rolls that
// policy back alone. A toast reports the outcome: the deleted one by its name or the count of them,
// "Deleted n of m" when some failed, or the failure when none was deleted.
export function useDeletePolicies() {
  const collection = useDbClient().collection(policiesCollection);

  return useCallback(
    async (policies: Array<PolicyResponse>): Promise<DeletePoliciesResult> => {
      const results = await Promise.allSettled(
        policies.map(async ({ id }) => collection.delete(id).when("settled")),
      );
      const failures = results.flatMap((result) =>
        result.status === "rejected" ? [result.reason] : [],
      );
      const count = policies.length;
      const deleted = count - failures.length;
      if (failures.length === 0) {
        showToast({
          title:
            count === 1
              ? m.policyDeleted({ name: policyName(policies[0]) })
              : m.policiesDeleted({ count }),
          variant: "success",
        });
      } else if (deleted > 0) {
        showToast({ title: m.policiesDeletedPartly({ deleted, count }), variant: "danger" });
      } else {
        const isForbidden = failures.every((error) => apiProblem(error).status === 403);
        showToast({
          title: isForbidden
            ? m.policiesDeleteForbidden({ count })
            : m.policiesDeleteFailed({ count }),
          variant: "danger",
        });
      }
      return { deleted, count };
    },
    [collection],
  );
}
