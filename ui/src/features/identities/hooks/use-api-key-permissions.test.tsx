import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useAPIKeyPermissions } from "@/features/identities/hooks/use-api-key-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { Action } from "@/features/permissions/types/action.ts";

const graceId = "00000000-0000-4000-8000-000000000003";

// Renders the hook for grace once the owner list, which permissions() answers, has loaded.
async function render(allowedActions: ReadonlyArray<Action>) {
  server.use(...signedIn());
  server.use(permissions(allowedActions));
  const { result } = renderHookWithClient(() => useAPIKeyPermissions(graceId));
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

const key = { id: "00000000-0000-4000-8000-0000000000a1", name: "ci" };

describe("useAPIKeyPermissions", () => {
  it("may read and view the keys with apikey:read", async () => {
    const result = await render(["apikey:read"]);

    expect(result.current).toMatchObject({
      canRead: true,
      canCreate: false,
      canSetExpiry: false,
      canView: true,
    });
  });

  it("may create a key with apikey:create:name, and set its expiry with its own action", async () => {
    const nameOnly = await render(["apikey:create:name"]);
    expect(nameOnly.current).toMatchObject({
      canRead: false,
      canCreate: true,
      canSetExpiry: false,
      canView: true,
    });

    const both = await render(["apikey:create:name", "apikey:create:expiresAt"]);
    expect(both.current).toMatchObject({ canCreate: true, canSetExpiry: true });
  });

  it("views the tab with any create action", async () => {
    const result = await render(["apikey:create:expiresAt"]);

    expect(result.current).toMatchObject({ canCreate: false, canView: true });
  });

  it("views nothing without a read or a create", async () => {
    const result = await render(["identity:read", "password:read"]);

    expect(result.current).toMatchObject({
      canRead: false,
      canCreate: false,
      canSetExpiry: false,
      canView: false,
    });
  });

  it("deletes a key that allows apikey:delete, and none without allowedActions", async () => {
    const result = await render(["apikey:read"]);

    expect(result.current.of({ ...key, allowedActions: ["apikey:delete"] })).toEqual({
      canDelete: true,
    });
    expect(result.current.of({ ...key, allowedActions: [] })).toEqual({ canDelete: false });
    expect(result.current.of(key)).toEqual({ canDelete: false });
  });
});
