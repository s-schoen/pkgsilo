import { queryOptions } from "@tanstack/react-query";
import { notFound } from "@tanstack/react-router";

import { getGetPasswordQueryKey, getPassword } from "@/api/gen/client/passwords/passwords.ts";
import { untagged } from "@/api/query-key.ts";
import { passwordReadAction } from "@/features/identities/hooks/use-password-permissions.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";

import type { PasswordResponse } from "@/api/gen/client/model/passwordResponse.ts";
import type { PermissionsResponse } from "@/features/permissions/api/permissions-query.ts";
import type { QueryClient } from "@tanstack/react-query";

// An identity's password, or null for an identity without one.
export type Password = PasswordResponse | null;

// The query of an identity's password (GET /identities/{id}/password). The API answers 404 both for
// an identity without a password and for one whose password the actor may not read: the page asks
// only where the owner list has password:read, so a 404 is a password that isn't set (null).
// Setting one invalidates it, which refetches it.
export function passwordQueryOptions(identityId: string) {
  return queryOptions({
    queryKey: untagged(getGetPasswordQueryKey(identityId)),
    queryFn: async ({ signal }): Promise<Password> => {
      try {
        const response = await getPassword(identityId, { signal });
        return response.data.data;
      } catch (error) {
        if (apiProblem(error).status === 404) {
          return null;
        }
        throw error;
      }
    },
  });
}

// Refreshes what tells how the actor may set the password of the identity identityId: the
// permissions on the resources that the identity owns, and the password with its allowedActions.
export async function refreshPasswordPermissions(queryClient: QueryClient, identityId: string) {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: permissionsQueryOptions(identityId).queryKey }),
    queryClient.invalidateQueries({ queryKey: passwordQueryOptions(identityId).queryKey }),
  ]);
}

// Loads what the identity page's password needs, for the route's loader: the permissions on the
// resources that the identity owns and, where they allow reading the password, its password. The
// API doesn't find the owner list of an identity that isn't there, since it doesn't exist or the
// actor can't read it: that's a page that doesn't exist (notFound), even while identitiesCollection
// still holds the identity from before. A password that fails to load doesn't hold up the page with
// the retries: the loader tries it once, the page then shows without its row, and usePassword loads
// it again.
export async function preloadPassword(queryClient: QueryClient, identityId: string) {
  let response: PermissionsResponse;
  try {
    response = await queryClient.fetchQuery(permissionsQueryOptions(identityId));
  } catch (error) {
    if (apiProblem(error).status === 404) {
      throw notFound();
    }
    // Any other error fails the page, whose usePermissions throws it.
    return;
  }
  if (allowsAction(allowedActionsOf(response), passwordReadAction)) {
    await queryClient.prefetchQuery({ ...passwordQueryOptions(identityId), retry: false });
  }
}
