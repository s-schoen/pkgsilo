import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  allowedActions: ["repository:delete", "repository:update:description"],
};

const nothing = {
  canDelete: false,
  canEdit: { description: false, signingKeyId: false },
  canReadDistributions: false,
  canCreateDistribution: false,
  canUpdateDistribution: false,
  canDeleteDistribution: false,
  canPull: false,
  canViewDistributions: false,
};

// Renders the hook once the permissions list has loaded.
async function render() {
  const { result } = renderHookWithClient(() => useRepositoryPermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("useRepositoryPermissions", () => {
  it("may list with repository:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:read"]));

    const result = await render();

    expect(result.current.canList).toBe(true);
  });

  it("may not list without repository:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:create:name", "repository:create:format"]));

    const result = await render();

    expect(result.current.canList).toBe(false);
  });

  it("may create with the creates of the name and the format", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:create:name", "repository:create:format"]));

    const result = await render();

    expect(result.current.canCreate).toBe(true);
    expect(result.current.canCreateDescription).toBe(false);
    expect(result.current.canCreateSigningKey).toBe(false);
  });

  it.each(["repository:create:name", "repository:create:format"])(
    "may not create without the other create than %s",
    async (action) => {
      server.use(...signedIn());
      server.use(permissions(["repository:read", action, "repository:create:description"]));

      const result = await render();

      expect(result.current.canCreate).toBe(false);
    },
  );

  it("may create a description with repository:create:description", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:create:description"]));

    const result = await render();

    expect(result.current.canCreateDescription).toBe(true);
  });

  it("may create a signing key with repository:create:signingKeyId", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:create:signingKeyId"]));

    const result = await render();

    expect(result.current.canCreateSigningKey).toBe(true);
  });

  it("takes a repository's permissions from its allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of(internal)).toEqual({
      ...nothing,
      canDelete: true,
      canEdit: { description: true, signingKeyId: false },
    });
    expect(result.current.of({ ...internal, allowedActions: [] })).toEqual(nothing);
  });

  it.each([
    ["repository:delete", { canDelete: true }],
    ["repository:update:description", { canEdit: { description: true, signingKeyId: false } }],
    ["repository:update:signingKeyId", { canEdit: { description: false, signingKeyId: true } }],
    // Reading or creating distributions shows the Distributions tab.
    ["repository:readDistributions", { canReadDistributions: true, canViewDistributions: true }],
    ["repository:createDistribution", { canCreateDistribution: true, canViewDistributions: true }],
    ["repository:updateDistribution", { canUpdateDistribution: true }],
    ["repository:deleteDistribution", { canDeleteDistribution: true }],
    // Pulling some distribution shows a distribution's Use tab.
    ["repository:pull", { canPull: true }],
  ] as const)("allows only what %s allows", async (action, expected) => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of({ ...internal, allowedActions: [action] })).toEqual({
      ...nothing,
      ...expected,
    });
  });

  it("allows nothing on a row without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    // A new repository that the actor may not read comes without allowedActions.
    expect(result.current.of({ id: internal.id })).toEqual(nothing);
  });
});
