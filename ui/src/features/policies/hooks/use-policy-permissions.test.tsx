import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { usePolicyPermissions } from "@/features/policies/hooks/use-policy-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const administrators: PolicyResponse = {
  id: "00000000-0000-4000-8000-000000000201",
  allowedActions: ["policy:delete", "policy:update:name", "policy:update:source"],
};

const nothing = { canDelete: false, canEdit: { name: false, source: false } };

// Renders the hook once the permissions list has loaded.
async function render() {
  const { result } = renderHookWithClient(() => usePolicyPermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("usePolicyPermissions", () => {
  it("may list with policy:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["policy:read"]));

    const result = await render();

    expect(result.current.canList).toBe(true);
  });

  it("may not list without policy:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["policy:create:name", "policy:create:source"]));

    const result = await render();

    expect(result.current.canList).toBe(false);
  });

  it("may create with policy:create:name and policy:create:source", async () => {
    server.use(...signedIn());
    server.use(permissions(["policy:create:name", "policy:create:source"]));

    const result = await render();

    expect(result.current.canCreate).toBe(true);
  });

  it.each(["policy:create:name", "policy:create:source"] as const)(
    "may not create with %s alone",
    async (action) => {
      server.use(...signedIn());
      server.use(permissions(["policy:read", action]));

      const result = await render();

      expect(result.current.canCreate).toBe(false);
    },
  );

  it("takes a policy's permissions from its allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of(administrators)).toEqual({
      canDelete: true,
      canEdit: { name: true, source: true },
    });
    expect(result.current.of({ ...administrators, allowedActions: [] })).toEqual(nothing);
  });

  it.each([
    ["policy:delete", { canDelete: true }],
    ["policy:update:name", { canEdit: { name: true, source: false } }],
    ["policy:update:source", { canEdit: { name: false, source: true } }],
  ] as const)("allows only what %s allows", async (action, expected) => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of({ ...administrators, allowedActions: [action] })).toEqual({
      ...nothing,
      ...expected,
    });
  });

  it("allows nothing on a row without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    // A new policy that the actor may not read comes without allowedActions.
    expect(result.current.of({ id: administrators.id })).toEqual(nothing);
  });
});
