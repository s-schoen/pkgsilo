import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  createGroup,
  deleteGroup,
  getGetGroupQueryKey,
  getListGroupsQueryKey,
  listGroups,
  patchGroup,
} from "@/api/gen/client/groups/groups.ts";
import { untagged } from "@/api/query-key.ts";
import { isGroupNotFound } from "@/features/groups/utils/api-problem.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// The metadata of an insert into groupsCollection, which learns the API's group: the optimistic row
// has an id of the client's, and onCreated gets the created group with its own, as a create page
// needs to show it.
export type InsertGroupMetadata = {
  onCreated: (group: GroupResponse) => void;
};

function isInsertGroupMetadata(metadata: unknown): metadata is InsertGroupMetadata {
  return (
    typeof metadata === "object" &&
    metadata !== null &&
    "onCreated" in metadata &&
    typeof metadata.onCreated === "function"
  );
}

// The query key of the groups that the identity identityId is a member of (GET
// /groups?member=<id>), which the identity page's Groups tab lists: a change of the identity's
// memberships invalidates it, and a group's rename or deletion every identity's
// (invalidateIdentityGroups).
export function identityGroupsQueryKey(identityId: string) {
  return untagged(getListGroupsQueryKey({ member: identityId }));
}

// Invalidates the groups of every identity (identityGroupsQueryKey), which show a group's name and
// list it as long as it exists, but not groupsCollection's own list, whose rows the change wrote
// already.
function invalidateIdentityGroups(queryClient: QueryClient) {
  void queryClient.invalidateQueries({
    queryKey: getListGroupsQueryKey(),
    predicate: ({ queryKey: [, params] }) =>
      typeof params === "object" && params !== null && "member" in params,
  });
}

// Refreshes what the signed-in identity may do once its own memberships changed: its permissions,
// and the allowedActions of the groups (groupsCollection and the identities' groups), which a
// policy on membership decides, such as one that lets a group's members rename it.
export function invalidateOwnAccess(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix });
  void queryClient.invalidateQueries({ queryKey: getListGroupsQueryKey() });
}

// The most groups that a page of the API's list holds.
const pageSize = 100;

// Every group that the actor may read, with the fields it may read: the others are absent, as the
// API leaves them out. The pages' loaders preload it; the pages read it with useLiveQuery and change
// it through useDbClient().collection(groupsCollection). A change shows at once and is sent to the
// API; once the API answers, its answer replaces the change, and if it fails, the change rolls back
// and the caller's transaction rejects with the API's error.
export const groupsCollection = collectionOptions("groups", (client) => {
  const queryClient = client.requireDependency<QueryClient>("queryClient");

  return queryCollectionOptions({
    id: "groups",
    queryClient,
    queryKey: untagged(getListGroupsQueryKey()),
    // Every page, since the collection's queries see only what it has loaded.
    queryFn: async ({ signal }) => {
      const groups: Array<GroupResponse> = [];
      let offset: number | null = 0;
      while (offset !== null) {
        const page = await listGroups({ offset, limit: pageSize }, { signal });
        groups.push(...page.data.data);
        offset = page.data.pagination.nextOffset;
      }
      return groups;
    },
    getKey: (group) => group.id,
    onInsert: async ({ transaction, collection }) => {
      const created = await Promise.all(
        transaction.mutations.map(async ({ modified }) => {
          const response = await createGroup({ name: modified.name ?? "" });
          return response.data.data;
        }),
      );
      // The optimistic row has an id of the client's: the API's row, with its own id, replaces it.
      await collection.utils.writeUpsert(created);
      transaction.mutations.forEach(({ metadata }, index) => {
        // Promise.all keeps the order: the created group of each mutation is at its index.
        if (isInsertGroupMetadata(metadata)) {
          metadata.onCreated(created[index]);
        }
      });
    },
    // Patches only the fields that changed, so that a field the actor may not write, or another
    // user changed meanwhile, stays as it is.
    onUpdate: async ({ transaction, collection }) => {
      const updated = await Promise.all(
        transaction.mutations.map(async ({ key, changes }) => {
          const response = await patchGroup(String(key), { name: changes.name });
          return response.data.data;
        }),
      );
      await collection.utils.writeUpsert(updated);
      for (const { id } of updated) {
        void queryClient.invalidateQueries({ queryKey: getGetGroupQueryKey(id) });
      }
      invalidateIdentityGroups(queryClient);
    },
    onDelete: async ({ transaction, collection }) => {
      const keys = transaction.mutations.map(({ key }) => String(key));
      await Promise.all(
        keys.map(async (id) => {
          try {
            await deleteGroup(id);
          } catch (error) {
            // Deleted already, or hidden from the actor since: either way, it leaves the list.
            if (!isGroupNotFound(error)) {
              throw error;
            }
          }
        }),
      );
      // The group's memberships went with it, maybe the signed-in identity's too, which changes
      // what it may do, and the identities' lists of their groups no longer hold it.
      void queryClient.invalidateQueries({ queryKey: permissionsQueryKeyPrefix });
      invalidateIdentityGroups(queryClient);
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
    },
  });
});
