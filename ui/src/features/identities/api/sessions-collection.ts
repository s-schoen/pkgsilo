import {
  DeleteOperationItemNotFoundError,
  queryCollectionOptions,
} from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";

import {
  deleteSession,
  getListSessionsQueryKey,
  listSessions,
} from "@/api/gen/client/identity-sessions/identity-sessions.ts";
import { untagged } from "@/api/query-key.ts";
import { sessionReadAction } from "@/features/identities/hooks/use-session-permissions.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";
import { loadCollection } from "@/lib/load-collection.ts";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { DbClient } from "@tanstack/react-db";
import type { QueryClient, QueryKey } from "@tanstack/react-query";

// The most sessions that a page of the API's list holds.
const pageSize = 100;

// The query key of an identity's sessions. What ends sessions elsewhere, such as disabling the
// identity, invalidates it, which loads them again.
export function sessionsQueryKey(identityId: string): QueryKey {
  return untagged(getListSessionsQueryKey(identityId));
}

function createSessionsCollection(identityId: string) {
  const id = `sessions:${identityId}`;
  return collectionOptions(id, (client) =>
    queryCollectionOptions({
      id,
      queryClient: client.requireDependency<QueryClient>("queryClient"),
      queryKey: sessionsQueryKey(identityId),
      // Every page, since the collection's queries see only what it has loaded.
      queryFn: async ({ signal }) => {
        const sessions: Array<SessionResponse> = [];
        let offset: number | null = 0;
        while (offset !== null) {
          const page = await listSessions(identityId, { offset, limit: pageSize }, { signal });
          sessions.push(...page.data.data);
          offset = page.data.pagination.nextOffset;
        }
        return sessions;
      },
      getKey: (session) => session.id,
      // The identity page's loader waits for the first load, which the retries would hold up for
      // seconds; a refetch, as on the window's focus, loads the sessions again.
      retry: false,
      onDelete: async ({ transaction, collection }) => {
        const removeFromList = async (sessionId: string) => {
          try {
            await collection.utils.writeDelete(sessionId);
          } catch (error) {
            // A refetch removed it first.
            if (!(error instanceof DeleteOperationItemNotFoundError)) {
              throw error;
            }
          }
        };
        await Promise.all(
          transaction.mutations.map(async ({ key }) => {
            const sessionId = String(key);
            try {
              await deleteSession(identityId, sessionId);
            } catch (error) {
              // Ended or expired already, or hidden from the actor since, as its identity is:
              // either way, it leaves the list. A hidden one still works, so the caller gets the
              // error and doesn't report the session as ended.
              if (apiProblem(error).status === 404) {
                await removeFromList(sessionId);
              }
              throw error;
            }
            await removeFromList(sessionId);
          }),
        );
      },
    }),
  );
}

type SessionsCollection = ReturnType<typeof createSessionsCollection>;

// The descriptors by identity, so that each identity's stays the same object across renders.
const collections = new Map<string, SessionsCollection>();

// The active sessions of the identity identityId that the actor may read, one collection per
// identity (GET /identities/{id}/sessions). The identity page's loader preloads it
// (preloadSessions); the Sessions tab reads it with useLiveQuery and ends sessions by deleting them
// from it (useEndSessions). An ended session leaves at once and the delete is sent to the API; if it
// fails, the session comes back and the caller's transaction rejects with the API's error. After a
// 404 the transaction rejects too, but the session stays out of the list.
export function sessionsCollection(identityId: string): SessionsCollection {
  let collection = collections.get(identityId);
  if (collection === undefined) {
    collection = createSessionsCollection(identityId);
    collections.set(identityId, collection);
  }
  return collection;
}

// Loads the identity page's sessions, for the route's loader, where the permissions list without
// owner allows reading sessions (useSessionPermissions). It doesn't fail the page: the tab says that
// the sessions failed to load, and loads them again.
export async function preloadSessions(
  queryClient: QueryClient,
  dbClient: DbClient,
  identityId: string,
) {
  const response = await queryClient.ensureQueryData(permissionsQueryOptions());
  if (!allowsAction(allowedActionsOf(response), sessionReadAction)) {
    return;
  }
  try {
    await loadCollection(dbClient.collection(sessionsCollection(identityId)));
  } catch {
    // The tab shows the failure, with a button that loads the sessions again.
  }
}
