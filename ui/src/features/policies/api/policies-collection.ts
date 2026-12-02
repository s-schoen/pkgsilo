import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  createPolicy,
  deletePolicy,
  getGetPolicyQueryKey,
  getListPoliciesQueryKey,
  listPolicies,
  patchPolicy,
} from "@/api/gen/client/policies/policies.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";
import { isPolicyNotFound } from "@/features/policies/utils/api-problem.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// The metadata of an insert into policiesCollection, which learns the API's policy: the optimistic
// row has an id of the client's, and onCreated gets the created policy with its own, as a create
// page needs to show it.
export type InsertPolicyMetadata = {
  onCreated: (policy: PolicyResponse) => void;
};

function isInsertPolicyMetadata(metadata: unknown): metadata is InsertPolicyMetadata {
  return (
    typeof metadata === "object" &&
    metadata !== null &&
    "onCreated" in metadata &&
    typeof metadata.onCreated === "function"
  );
}

// Refreshes what the signed-in identity may do once the policies changed, which decide it: its
// permissions, and the policies' own allowedActions, which the policy that changed may decide too.
function invalidateAccess(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix });
  void queryClient.invalidateQueries({ queryKey: getListPoliciesQueryKey() });
}

// The most policies that a page of the API's list holds.
const pageSize = 100;

// Every policy that the actor may read, with the fields it may read: the others are absent, as the
// API leaves them out. The pages' loaders preload it; the pages read it with useLiveQuery and change
// it through useDbClient().collection(policiesCollection). A change shows at once and is sent to the
// API; once the API answers, its answer replaces the change, and if it fails, the change rolls back
// and the caller's transaction rejects with the API's error. A create, a change of a source and a
// delete change what the signed-in identity may do, so they refresh its permissions; a rename
// doesn't.
export const policiesCollection = collectionOptions("policies", (client) => {
  const queryClient = client.requireDependency<QueryClient>("queryClient");

  return queryCollectionOptions({
    id: "policies",
    queryClient,
    queryKey: getListPoliciesQueryKey(),
    // Every page, since the collection's queries see only what it has loaded.
    queryFn: async ({ signal }) => {
      const policies: Array<PolicyResponse> = [];
      let offset: number | null = 0;
      while (offset !== null) {
        const page = await listPolicies({ offset, limit: pageSize }, { signal });
        policies.push(...page.data.data);
        offset = page.data.pagination.nextOffset;
      }
      return policies;
    },
    getKey: (policy) => policy.id,
    onInsert: async ({ transaction, collection }) => {
      const created = await Promise.all(
        transaction.mutations.map(async ({ modified }) => {
          const response = await createPolicy({
            name: modified.name ?? "",
            source: modified.source ?? "",
          });
          return response.data.data;
        }),
      );
      // The optimistic row has an id of the client's: the API's row, with its own id, replaces it.
      await collection.utils.writeUpsert(created);
      transaction.mutations.forEach(({ metadata }, index) => {
        // Promise.all keeps the order: the created policy of each mutation is at its index.
        if (isInsertPolicyMetadata(metadata)) {
          metadata.onCreated(created[index]);
        }
      });
      invalidateAccess(queryClient);
    },
    // Patches only the fields that changed, so that a field the actor may not write, or another
    // user changed meanwhile, stays as it is.
    onUpdate: async ({ transaction, collection }) => {
      const updated = await Promise.all(
        transaction.mutations.map(async ({ key, changes }) => {
          const response = await patchPolicy(String(key), {
            name: changes.name,
            source: changes.source,
          });
          return response.data.data;
        }),
      );
      await collection.utils.writeUpsert(updated);
      for (const { id } of updated) {
        void queryClient.invalidateQueries({ queryKey: getGetPolicyQueryKey(id) });
      }
      if (transaction.mutations.some(({ changes }) => changes.source !== undefined)) {
        invalidateAccess(queryClient);
      }
    },
    onDelete: async ({ transaction, collection }) => {
      const keys = transaction.mutations.map(({ key }) => String(key));
      await Promise.all(
        keys.map(async (id) => {
          try {
            await deletePolicy(id);
          } catch (error) {
            // Deleted already, or hidden from the actor since: either way, it leaves the list.
            if (!isPolicyNotFound(error)) {
              throw error;
            }
          }
        }),
      );
      await Promise.all(
        keys.map(async (id) => {
          try {
            await collection.utils.writeDelete(id);
          } catch (error) {
            // A refetch removed it first.
            if (!(error instanceof DeleteOperationItemNotFoundError)) {
              throw error;
            }
          }
        }),
      );
      invalidateAccess(queryClient);
    },
  });
});
