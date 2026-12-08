import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useSigningKeyPermissions } from "@/features/signing-keys/hooks/use-signing-key-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  allowedActions: ["signingkey:delete", "signingkey:use"],
};

const nothing = {
  canDelete: false,
  canEdit: { name: false, description: false, expiresAt: false },
  canExport: false,
  canUse: false,
};

// Renders the hook once the permissions list has loaded.
async function render() {
  const { result } = renderHookWithClient(() => useSigningKeyPermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("useSigningKeyPermissions", () => {
  it("may list with signingkey:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["signingkey:read"]));

    const result = await render();

    expect(result.current.canList).toBe(true);
    expect(result.current.canGenerate).toBe(false);
    expect(result.current.canImport).toBe(false);
  });

  it("may not list without signingkey:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["signingkey:create:name", "signingkey:create:userIds"]));

    const result = await render();

    expect(result.current.canList).toBe(false);
  });

  it("may generate with the creates of the name and the user IDs", async () => {
    server.use(...signedIn());
    server.use(permissions(["signingkey:create:name", "signingkey:create:userIds"]));

    const result = await render();

    expect(result.current.canGenerate).toBe(true);
    expect(result.current.canImport).toBe(true);
    expect(result.current.canCreateDescription).toBe(false);
    expect(result.current.canCreateExpiry).toBe(false);
  });

  it("may import, but not generate, with the create of the name alone", async () => {
    server.use(...signedIn());
    server.use(permissions(["signingkey:create:name"]));

    const result = await render();

    expect(result.current.canGenerate).toBe(false);
    expect(result.current.canImport).toBe(true);
  });

  it("may create neither without the create of the name", async () => {
    server.use(...signedIn());
    server.use(
      permissions([
        "signingkey:create:userIds",
        "signingkey:create:description",
        "signingkey:create:expiresAt",
      ]),
    );

    const result = await render();

    expect(result.current.canGenerate).toBe(false);
    expect(result.current.canImport).toBe(false);
    expect(result.current.canCreateDescription).toBe(true);
    expect(result.current.canCreateExpiry).toBe(true);
  });

  it("takes a key's permissions from its allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of(releases)).toEqual({ ...nothing, canDelete: true, canUse: true });
    expect(result.current.of({ ...releases, allowedActions: [] })).toEqual(nothing);
  });

  it.each([
    ["signingkey:delete", { canDelete: true }],
    ["signingkey:update:name", { canEdit: { ...nothing.canEdit, name: true } }],
    ["signingkey:update:description", { canEdit: { ...nothing.canEdit, description: true } }],
    ["signingkey:update:expiresAt", { canEdit: { ...nothing.canEdit, expiresAt: true } }],
    ["signingkey:export", { canExport: true }],
    ["signingkey:use", { canUse: true }],
  ] as const)("allows only what %s allows", async (action, expected) => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of({ ...releases, allowedActions: [action] })).toEqual({
      ...nothing,
      ...expected,
    });
  });

  it("allows nothing on a row without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    // A new key that the actor may not read comes without allowedActions.
    expect(result.current.of({ id: releases.id })).toEqual(nothing);
  });
});
