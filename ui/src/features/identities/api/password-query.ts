import { queryOptions } from "@tanstack/react-query";

import { getGetPasswordQueryKey, getPassword } from "@/api/gen/client/passwords/passwords.ts";
import { passwordReadAction } from "@/features/identities/hooks/use-password-permissions.ts";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import {
  allowedActionsOf,
  allowsAction,
  permissionsQueryOptions,
} from "@/features/permissions/api/permissions-query.ts";

import type { PasswordResponse } from "@/api/gen/client/model/passwordResponse.ts";
import type { QueryClient } from "@tanstack/react-query";

// An identity's password, or null for an identity without one.
export type Password = PasswordResponse | null;

// The query of an identity's password (GET /identities/{id}/password). The API answers 404 both for
// an identity without a password and for one whose password the actor may not read: the page asks
// only where the owner list has password:read, so a 404 is a password that isn't set (null).
// Setting one invalidates it, which refetches it.
export function passwordQueryOptions(identityId: string) {
  return queryOptions({
    queryKey: getGetPasswordQueryKey(identityId),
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

// Loads what the identity page's password needs, for the route's loader: the permissions on the
// resources that the identity owns and, where they allow reading the password, its password. Neither fails
// the page: the owner list of an identity that isn't there fails, which the page shows as a page
// that doesn't exist, and a password that fails to load hides its row.
export async function preloadPassword(queryClient: QueryClient, identityId: string) {
  const ownerPermissions = permissionsQueryOptions(identityId);
  await queryClient.prefetchQuery(ownerPermissions);
  const response = queryClient.getQueryData(ownerPermissions.queryKey);
  if (response === undefined) {
    return;
  }
  if (allowsAction(allowedActionsOf(response), passwordReadAction)) {
    await queryClient.prefetchQuery(passwordQueryOptions(identityId));
  }
}
