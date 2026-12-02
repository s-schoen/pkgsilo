import { waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { renderHookWithClient } from "@/test/render.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn } from "@/test/session.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

const admins: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000101",
  allowedActions: [
    "group:delete",
    "group:update:name",
    "group:readMembers",
    "group:addMember",
    "group:removeMember",
  ],
};

const nothing = {
  canDelete: false,
  canEdit: { name: false },
  canReadMembers: false,
  canAddMember: false,
  canRemoveMember: false,
  canViewMembers: false,
};

// Renders the hook once the permissions list has loaded.
async function render() {
  const { result } = renderHookWithClient(() => useGroupPermissions());
  await waitFor(() => {
    expect(result.current).not.toBeNull();
  });
  return result;
}

describe("useGroupPermissions", () => {
  it("may list with group:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:read"]));

    const result = await render();

    expect(result.current.canList).toBe(true);
  });

  it("may not list without group:read", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:create:name"]));

    const result = await render();

    expect(result.current.canList).toBe(false);
  });

  it("may create with group:create:name", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:create:name"]));

    const result = await render();

    expect(result.current.canCreate).toBe(true);
  });

  it("may read memberships with group:readMembers", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:readMembers"]));

    const result = await render();

    expect(result.current.canReadMemberships).toBe(true);
  });

  it("may not read memberships without group:readMembers", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:read", "group:addMember"]));

    const result = await render();

    expect(result.current.canReadMemberships).toBe(false);
  });

  it("may not create without group:create:name", async () => {
    server.use(...signedIn());
    server.use(permissions(["group:read", "group:update:name"]));

    const result = await render();

    expect(result.current.canCreate).toBe(false);
  });

  it("takes a group's permissions from its allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of(admins)).toEqual({
      canDelete: true,
      canEdit: { name: true },
      canReadMembers: true,
      canAddMember: true,
      canRemoveMember: true,
      canViewMembers: true,
    });
    expect(result.current.of({ ...admins, allowedActions: [] })).toEqual(nothing);
  });

  it.each([
    ["group:delete", { canDelete: true }],
    ["group:update:name", { canEdit: { name: true } }],
    ["group:readMembers", { canReadMembers: true, canViewMembers: true }],
    ["group:addMember", { canAddMember: true, canViewMembers: true }],
    ["group:removeMember", { canRemoveMember: true }],
  ] as const)("allows only what %s allows", async (action, expected) => {
    server.use(...signedIn());
    const result = await render();

    expect(result.current.of({ ...admins, allowedActions: [action] })).toEqual({
      ...nothing,
      ...expected,
    });
  });

  it("allows nothing on a row without allowedActions", async () => {
    server.use(...signedIn());
    const result = await render();

    // A new group that the actor may not read comes without allowedActions.
    expect(result.current.of({ id: admins.id })).toEqual(nothing);
  });
});
