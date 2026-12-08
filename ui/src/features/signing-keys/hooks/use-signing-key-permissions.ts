import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// The creates of the fields that a generated key needs: generating one needs them all. The user ID
// that userName and userEmail form is the field userIds.
export const signingKeyGenerateActions = [
  "signingkey:create:name",
  "signingkey:create:userIds",
] as const satisfies ReadonlyArray<Action>;

// The creates of the fields that an imported key needs: its name; its user IDs come from the key.
export const signingKeyImportActions = [
  "signingkey:create:name",
] as const satisfies ReadonlyArray<Action>;

// What the signed-in identity may do to one signing key. Its user IDs, fingerprint and algorithm
// come from the key material and never change.
export type SigningKeyPermissions = {
  canDelete: boolean;
  canEdit: { name: boolean; description: boolean; expiresAt: boolean };
  // Whether it may download the unprotected private key.
  canExport: boolean;
  // Whether it may link a repository to the key, which then signs it.
  canUse: boolean;
};

// What the signed-in identity may do with signing keys, as named booleans for the JSX: canList, to
// open the signing keys list (the action that the navigation's entry checks too); canGenerate and
// canImport, the two ways to create one; canCreateDescription and canCreateExpiry, whether a new
// key may have a description or, generated, an expiry, whose inputs hide otherwise; and
// of(signingKey) for one key, from its allowedActions. It's the only place with the signing key
// action strings.
export function useSigningKeyPermissions() {
  const { can } = usePermissions();

  const canList = can("signingkey:read");
  const canGenerate = signingKeyGenerateActions.every((action) => can(action));
  const canImport = signingKeyImportActions.every((action) => can(action));
  const canCreateDescription = can("signingkey:create:description");
  const canCreateExpiry = can("signingkey:create:expiresAt");
  const of = useCallback(
    (signingKey: SigningKeyResponse): SigningKeyPermissions => ({
      canDelete: allows(signingKey, "signingkey:delete"),
      canEdit: {
        name: allows(signingKey, "signingkey:update:name"),
        description: allows(signingKey, "signingkey:update:description"),
        expiresAt: allows(signingKey, "signingkey:update:expiresAt"),
      },
      canExport: allows(signingKey, "signingkey:export"),
      canUse: allows(signingKey, "signingkey:use"),
    }),
    [],
  );

  return { canList, canGenerate, canImport, canCreateDescription, canCreateExpiry, of };
}
