import { useCallback } from "react";

import { usePermissions } from "@/features/permissions/hooks/use-permissions.ts";
import { allows } from "@/features/permissions/utils/allows.ts";

import type { Password } from "@/features/identities/api/password-query.ts";
import type { Action } from "@/features/permissions/types/action.ts";

// Reading an identity's password, which the owner list tells: the route's loader loads the password
// only with it (preloadPassword).
export const passwordReadAction = "password:read" satisfies Action;

// What the signed-in identity may do to an identity's password: reset it, without the current one,
// which also sets a first one, or change it, with the current one.
export type PasswordPermissions = {
  canResetPassword: boolean;
  canChangePassword: boolean;
};

// What the signed-in identity may do with the password of the identity identityId, as named
// booleans for the JSX: canReadPassword, from the permissions on the resources that identity owns,
// and of(password) for the rest. A password that's there tells exactly, by its allowedActions;
// without one, the owner list tells: for an identity without a password (null), only a reset sets
// one, and while the password is unknown (undefined), as it's loading or failed to load, the list
// tells both. It's the only place with the password action strings. It suspends until the owner
// list has loaded, which the route's loader loads first (preloadPassword).
export function usePasswordPermissions(identityId: string) {
  const { can } = usePermissions(identityId);

  const canReadPassword = can(passwordReadAction);
  const canReset = can("password:reset");
  const canChange = can("password:change");
  const of = useCallback(
    (password: Password | undefined): PasswordPermissions => {
      if (password === undefined) {
        return { canResetPassword: canReset, canChangePassword: canChange };
      }
      if (password === null) {
        return { canResetPassword: canReset, canChangePassword: false };
      }
      return {
        canResetPassword: allows(password, "password:reset"),
        canChangePassword: allows(password, "password:change"),
      };
    },
    [canReset, canChange],
  );

  return { canReadPassword, of };
}
