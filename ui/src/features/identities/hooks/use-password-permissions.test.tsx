import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { usePasswordPermissions } from "@/features/identities/hooks/use-password-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { PasswordResponse } from "@/api/gen/client/model/passwordResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

const graceId = "00000000-0000-4000-8000-000000000003";
const setAt = new Date().toISOString();

// Renders the hook for grace once the owner list, which permissions() answers, has loaded.
async function render(allowedActions: ReadonlyArray<Action>) {
  server.use(...signedIn());
  server.use(permissions(allowedActions));
  const { result } = renderHookWithClient(() => usePasswordPermissions(graceId));
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("usePasswordPermissions", () => {
  it("may read the password with password:read", async () => {
    const result = await render(["password:read"]);

    expect(result.current.canReadPassword).toBe(true);
  });

  it("may not read the password without password:read", async () => {
    const result = await render(["password:reset", "password:change"]);

    expect(result.current.canReadPassword).toBe(false);
  });

  it("takes a password's permissions from its allowedActions", async () => {
    // The owner list allows both; the password tells exactly.
    const result = await render(["password:read", "password:reset", "password:change"]);
    const password = (allowedActions: PasswordResponse["allowedActions"]) => ({
      setAt,
      allowedActions,
    });

    expect(result.current.of(password(["password:reset"]))).toEqual({
      canResetPassword: true,
      canChangePassword: false,
    });
    expect(result.current.of(password(["password:change"]))).toEqual({
      canResetPassword: false,
      canChangePassword: true,
    });
    // A password without allowedActions allows nothing.
    expect(result.current.of(password(undefined))).toEqual({
      canResetPassword: false,
      canChangePassword: false,
    });
  });

  it("sets a first password only by a reset, as the owner list allows", async () => {
    const both = await render(["password:reset", "password:change"]);
    expect(both.current.of(null)).toEqual({ canResetPassword: true, canChangePassword: false });

    const changeOnly = await render(["password:change"]);
    expect(changeOnly.current.of(null)).toEqual({
      canResetPassword: false,
      canChangePassword: false,
    });
  });

  it("takes an unknown password's permissions from the owner list", async () => {
    const reset = await render(["password:reset"]);
    expect(reset.current.of(undefined)).toEqual({
      canResetPassword: true,
      canChangePassword: false,
    });

    const change = await render(["password:change"]);
    expect(change.current.of(undefined)).toEqual({
      canResetPassword: false,
      canChangePassword: true,
    });
  });
});
