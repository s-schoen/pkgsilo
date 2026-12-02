import { queryCollectionOptions } from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import { listGroups } from "@/api/gen/client/groups/groups.ts";
import { identityGroupsQueryKey } from "@/features/groups/api/groups-collection.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient } from "@tanstack/react-query";

// Reading the members of groups, which the permissions list without owner tells: the identity page
// shows the groups of its identity to an actor that may read them, and the list of an identity's
// groups is the groups that it's a member of and whose members the actor may read (GET
// /groups?member=). The identity page's loader loads them only then (preloadIdentityGroups).
export const identityGroupsReadAction = "group:readMembers" as const;

// The most groups that a page of the API's list holds.
const pageSize = 100;

function createIdentityGroupsCollection(identityId: string) {
  const id = `identity-groups:${identityId}`;
  return collectionOptions(id, (client) =>
    queryCollectionOptions<GroupResponse>({
      id,
      queryClient: client.requireDependency<QueryClient>("queryClient"),
      queryKey: identityGroupsQueryKey(identityId),
      // Every page, since the collection's queries see only what it has loaded.
      queryFn: async ({ signal }) => {
        const groups: Array<GroupResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listGroups(
            { member: identityId, offset, limit: pageSize },
            { signal },
          );
          groups.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return groups;
      },
      getKey: (group) => group.id,
      // The identity page's loader waits for the first load, which the retries would hold up for
      // seconds; a refetch, as on the window's focus, loads the groups again.
      retry: false,
    }),
  );
}

type IdentityGroupsCollection = ReturnType<typeof createIdentityGroupsCollection>;

// The descriptors by identity, so that each identity's stays the same object across renders.
const collections = new Map<string, IdentityGroupsCollection>();

// The groups that the identity identityId is a member of, which the actor may read, one collection
// per identity: the identity page's Groups tab reads it with useLiveQuery. It is read-only. The
// route's loader preloads it (preloadIdentityGroups); adding or removing a member invalidates its
// query key (identityGroupsQueryKey).
export function identityGroupsCollection(identityId: string): IdentityGroupsCollection {
  let collection = collections.get(identityId);
  if (collection === undefined) {
    collection = createIdentityGroupsCollection(identityId);
    collections.set(identityId, collection);
  }
  return collection;
}

// Loads the identity page's groups, for the route's loader, where the permissions list without
// owner allows reading group members (identityGroupsReadAction). It doesn't fail the page: groups
// that fail to load leave the tab empty.
export async function preloadIdentityGroups(
  queryClient: QueryClient,
  dbClient: DbClient,
  identityId: string,
) {
  const response = await queryClient.ensureQueryData(permissionsQueryOptions());
  if (!allowsAction(allowedActionsOf(response), identityGroupsReadAction)) {
    return;
  }
  try {
    await dbClient.collection(identityGroupsCollection(identityId)).preload();
  } catch {
    // The tab shows the groups once a refetch loads them.
  }
}
