import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import {
  invalidPolicyReason,
  invalidSourceMessage,
  isPolicyNameTaken,
} from "@/features/policies/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { CreatePolicyRequest } from "@/api/gen/client/model/createPolicyRequest.ts";
import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { InsertPolicyMetadata } from "@/features/policies/api/policies-collection.ts";

// The outcome of a create: the created policy, with the API's id and perhaps nothing else, as an
// actor who may create but not read a policy gets only its id; a taken name, for the form to show
// on its field; a source that isn't a valid policy, with the message for the source's field, which
// holds the server's reason; or another failure, which a toast has shown already.
export type CreatePolicyResult =
  | { status: "created"; policy: PolicyResponse }
  | { status: "name-taken" }
  | { status: "invalid-source"; message: string }
  | { status: "failed" };

// Creates a policy, for the create page: it inserts it into policiesCollection, which sends it to
// the API, and resolves once the API has answered. A failure other than a taken name or an invalid
// source, a denied one (403) too, shows a toast.
export function useCreatePolicy() {
  const collection = useDbClient().collection(policiesCollection);

  return useCallback(
    async (request: CreatePolicyRequest): Promise<CreatePolicyResult> => {
      let created: PolicyResponse | undefined;
      const metadata: InsertPolicyMetadata = {
        onCreated: (policy) => {
          created = policy;
        },
      };
      try {
        // The API gives the policy its id, which replaces this one once it has answered.
        await collection
          .insert({ id: crypto.randomUUID(), ...request }, { metadata })
          .when("settled");
      } catch (error) {
        if (isPolicyNameTaken(error)) {
          return { status: "name-taken" };
        }
        const reason = invalidPolicyReason(error);
        if (reason !== undefined) {
          return { status: "invalid-source", message: invalidSourceMessage(reason) };
        }
        showToast({
          title:
            apiProblem(error).status === 403 ? m.policyCreateForbidden() : m.policyCreateFailed(),
          variant: "danger",
        });
        return { status: "failed" };
      }
      if (created === undefined) {
        throw new Error("the policies collection didn't report the created policy");
      }
      return { status: "created", policy: created };
    },
    [collection],
  );
}
