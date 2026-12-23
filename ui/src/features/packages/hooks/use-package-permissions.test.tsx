import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { usePackagePermissions } from "@/features/packages/hooks/use-package-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

const hello: PackageResponse = {
  id: "00000000-0000-4000-8000-000000000501",
  allowedActions: ["package:delete", "package:download"],
};

const nothing = {
  canDelete: false,
  canReadDependencies: false,
  canDownload: false,
  canPublish: false,
  canUnpublish: false,
};

// Renders the hook once the permissions list has loaded.
async function render() {
  const { result } = renderHookWithClient(() => usePackagePermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("usePackagePermissions", () => {
  it("may read and create with package:read and package:create", async () => {
    server.use(...signedIn());
    server.use(permissions(["package:read", "package:create"]));

    const result = await render();

    expect(result.current.canRead).toBe(true);
    expect(result.current.canCreate).toBe(true);
  });

  it("may neither read nor create without their actions", async () => {
    server.use(...signedIn());
    server.use(permissions(["repository:read", "package:delete"]));

    const result = await render();

    expect(result.current.canRead).toBe(false);
    expect(result.current.canCreate).toBe(false);
  });

  it("takes a package's permissions from its allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of(hello)).toEqual({ ...nothing, canDelete: true, canDownload: true });
    expect(result.current.of({ ...hello, allowedActions: [] })).toEqual(nothing);
  });

  it.each([
    ["package:delete", { canDelete: true }],
    ["package:readDependencies", { canReadDependencies: true }],
    ["package:download", { canDownload: true }],
    ["package:publish", { canPublish: true }],
    ["package:unpublish", { canUnpublish: true }],
  ] as const)("allows only what %s allows", async (action, expected) => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of({ ...hello, allowedActions: [action] })).toEqual({
      ...nothing,
      ...expected,
    });
  });

  it("allows nothing on a row without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    // An uploaded package that the actor may not read comes without allowedActions.
    expect(result.current.of({ id: hello.id })).toEqual(nothing);
  });
});
