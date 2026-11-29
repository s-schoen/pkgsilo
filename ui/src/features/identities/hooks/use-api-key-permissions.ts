import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// Reading API keys, which the permissions list without owner tells: the owner list holds only an API
// key's creates, since an identity may own many keys (feature/permission/service). The route's
// loader loads the keys only with it (preloadAPIKeys).
export const apiKeyReadAction = "apikey:read" satisfies Action;

// What the signed-in identity may do to one API key.
export type APIKeyPermissions = {
  canDelete: boolean;
};

// What the signed-in identity may do with the API keys of the identity identityId, as named
// booleans for the JSX: canRead, to list them, from the permissions list without owner, which errs
// toward yes (the API then lists none); from the permissions on the resources that identity owns,
// canCreate, which needs the name, a new key's one required field; canSetExpiry, without
// which a new key never expires; canView, whether the identity page shows the API keys tab at all,
// which it does to an actor that may read or create them; and of(key) for one key, from its
// allowedActions. It's the only place with the API key action strings. It suspends until the owner
// list has loaded, which the route's loader loads first (preloadPassword).
export function useAPIKeyPermissions(identityId: string) {
  const { can: canOnSome } = usePermissions();
  const { can } = usePermissions(identityId);

  const canRead = canOnSome(apiKeyReadAction);
  const canCreate = can("apikey:create:name");
  const canSetExpiry = can("apikey:create:expiresAt");
  const canView = canRead || canCreate || canSetExpiry;
  const of = useCallback(
    (key: KeyResponse): APIKeyPermissions => ({ canDelete: allows(key, "apikey:delete") }),
    [],
  );

  return { canRead, canCreate, canSetExpiry, canView, of };
}
