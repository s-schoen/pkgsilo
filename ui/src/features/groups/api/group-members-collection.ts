import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  getListGroupMembersQueryKey,
  listGroupMembers,
  removeGroupMember,
} from "@/api/gen/client/groups/groups.ts";
import { untagged } from "@/api/query-key.ts";
import {
  groupsCollection,
  identityGroupsQueryKey,
} from "@/features/groups/api/groups-collection.ts";
import { canReadGroupMembers } from "@/features/groups/hooks/use-group-permissions.ts";
import { isMemberNotFound } from "@/features/groups/utils/api-problem.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// The most members that a page of the API's list holds.
const pageSize = 100;

// A member's key: its identity's id, which the API always sends, since every member of the list is
// readable to an actor that may read it.
export function memberKey(member: MemberResponse): string {
  return member.identityId ?? "";
}

function createGroupMembersCollection(groupId: string) {
  const id = `group-members:${groupId}`;
  return collectionOptions(id, (client) => {
    const queryClient = client.requireDependency<QueryClient>("queryClient");

    return queryCollectionOptions({
      id,
      queryClient,
      queryKey: untagged(getListGroupMembersQueryKey(groupId)),
      // Every page, in the order the API added them, since the collection's queries see only what
      // it has loaded.
      queryFn: async ({ signal }) => {
        const members: Array<MemberResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listGroupMembers(groupId, { offset, limit: pageSize }, { signal });
          members.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return members;
      },
      getKey: memberKey,
      // The group page's loader waits for the first load, which the retries would hold up for
      // seconds; a refetch, as on the window's focus, loads the members again.
      retry: false,
      onDelete: async ({ transaction, collection }) => {
        const identityIds = transaction.mutations.map(({ key }) => String(key));
        await Promise.all(
          identityIds.map(async (identityId) => {
            try {
              await removeGroupMember(groupId, identityId);
            } catch (error) {
              // Removed already: either way, it leaves the list.
              if (!isMemberNotFound(error)) {
                throw error;
              }
            }
          }),
        );
        // The identities' own lists of their groups no longer hold this one.
        for (const identityId of identityIds) {
          void queryClient.invalidateQueries({ queryKey: identityGroupsQueryKey(identityId) });
        }
        await Promise.all(
          identityIds.map(async (identityId) => {
            try {
              await collection.utils.writeDelete(identityId);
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
}

type GroupMembersCollection = ReturnType<typeof createGroupMembersCollection>;

// The descriptors by group, so that each group's stays the same object across renders.
const collections = new Map<string, GroupMembersCollection>();

// The members of the group groupId, in the order they were added, one collection per group, since
// the API lists them per group (GET /groups/{id}/members). The group page's loader preloads it
// (preloadGroupMembers); the members tab reads it with useLiveQuery and removes from it through
// useDbClient().collection(groupMembersCollection(groupId)). A removal shows at once and is sent to
// the API; if it fails, the member comes back and the caller's transaction rejects with the API's
// error. Adding a member goes through the generated addGroupMember, whose PUT answers no body, and
// then invalidates the query key. Its query key is the list's, so that a denied write refreshes it
// (invalidateOnForbidden).
export function groupMembersCollection(groupId: string): GroupMembersCollection {
  let collection = collections.get(groupId);
  if (collection === undefined) {
    collection = createGroupMembersCollection(groupId);
    collections.set(groupId, collection);
  }
  return collection;
}

// Loads the group page's members, for the route's loader, once groupsCollection has loaded, where
// the group allows reading its members (useGroupPermissions). It doesn't fail the page: the tab
// says that the members failed to load, and loads them again.
export async function preloadGroupMembers(dbClient: DbClient, groupId: string) {
  const group = dbClient.collection(groupsCollection).get(groupId);
  if (group === undefined || !canReadGroupMembers(group)) {
    return;
  }
  try {
    await loadCollection(dbClient.collection(groupMembersCollection(groupId)));
  } catch {
    // The tab shows the failure, with a button that loads the members again.
  }
}
