import { describe, expect, it } from "vitest";

import { fixedGroups, fixedMemberships } from "@/mocks/groups-data.ts";
import { createGroupsStore } from "@/mocks/groups-store.ts";
import { adminId, fixedIdentities, pkgsiloId } from "@/mocks/identities-data.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { MembershipRecord } from "@/mocks/groups-data.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const identityId = "00000000-0000-4000-8000-0000000000cc";
const otherIdentityId = "00000000-0000-4000-8000-0000000000dd";
const at = new Date("2026-11-22T12:00:00Z");
const page = { offset: 0, limit: 10 };

const ops: GroupResponse = {
  id: "00000000-0000-4000-8000-000000000001",
  name: "ops",
  createdBy: pkgsiloId,
  updatedBy: pkgsiloId,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};
const dev: GroupResponse = { ...ops, id: "00000000-0000-4000-8000-000000000002", name: "dev" };

const membership: MembershipRecord = {
  groupId: ops.id,
  identityId,
  createdBy: pkgsiloId,
  createdAt: "2026-01-02T00:00:00Z",
};

function storeOf(
  groups: Array<GroupResponse> = [ops, dev],
  memberships: Array<MembershipRecord> = [membership],
) {
  return createGroupsStore({
    groups,
    memberships,
    actorId: () => actorId,
    now: () => at,
    newId: () => newId,
  });
}

// The value of a result that must have succeeded.
function valueOf<T>(result: StoreResult<T>): T {
  if (!result.ok) {
    throw new Error(`expected success, got ${result.problem.type}`);
  }
  return result.value;
}

// The problem of a result that must have failed.
function problemOf<T>(result: StoreResult<T>) {
  if (result.ok) {
    throw new Error("expected a problem");
  }
  return result.problem;
}

describe("fixedGroups", () => {
  it("holds groups that refer to fixed identities or to pkgsilo", () => {
    const identityIds = [...fixedIdentities.map(({ id }) => id), pkgsiloId];
    const ids = new Set(fixedGroups.map(({ id }) => id));
    const names = new Set(fixedGroups.map(({ name }) => name));

    expect(fixedGroups.length).toBeGreaterThanOrEqual(8);
    expect(ids.size).toBe(fixedGroups.length);
    expect(names.size).toBe(fixedGroups.length);
    for (const { createdBy, updatedBy } of fixedGroups) {
      expect(identityIds).toContain(createdBy);
      expect(identityIds).toContain(updatedBy);
    }
    expect(fixedGroups.some(({ createdBy }) => createdBy === pkgsiloId)).toBe(true);
  });

  it("has memberships of fixed identities, the admin in some, and an empty group", () => {
    const identityIds = fixedIdentities.map(({ id }) => id);
    const groupIds = fixedGroups.map(({ id }) => id);

    for (const { groupId, identityId: member, createdBy } of fixedMemberships) {
      expect(groupIds).toContain(groupId);
      expect(identityIds).toContain(member);
      expect([...identityIds, pkgsiloId]).toContain(createdBy);
    }
    expect(fixedMemberships.filter((m) => m.identityId === adminId).length).toBeGreaterThan(1);
    expect(fixedGroups.some(({ id }) => !fixedMemberships.some((m) => m.groupId === id))).toBe(
      true,
    );
  });

  it("starts a store", () => {
    const store = createGroupsStore({ actorId: () => adminId });

    expect(store.list({ offset: 0, limit: 100 }, { member: adminId }).data.length).toBeGreaterThan(
      1,
    );
  });
});

describe("createGroupsStore", () => {
  describe("list", () => {
    it("pages the groups in their order, with the offset of the next page", () => {
      const store = storeOf();

      expect(store.list({ offset: 0, limit: 1 })).toEqual({
        data: [ops],
        pagination: { offset: 0, limit: 1, nextOffset: 1 },
      });
      expect(store.list({ offset: 1, limit: 1 })).toEqual({
        data: [dev],
        pagination: { offset: 1, limit: 1, nextOffset: null },
      });
    });

    it("lists only a member's groups", () => {
      const store = storeOf();

      expect(store.list(page, { member: identityId }).data).toEqual([ops]);
      expect(store.list(page, { member: otherIdentityId }).data).toEqual([]);
    });

    it("lists only the group with the name, and the member if both are given", () => {
      const store = storeOf();

      expect(store.list(page, { name: ops.name }).data).toEqual([ops]);
      expect(store.list(page, { name: "missing" }).data).toEqual([]);
      expect(store.list(page, { name: ops.name, member: identityId }).data).toEqual([ops]);
      expect(store.list(page, { name: dev.name, member: identityId }).data).toEqual([]);
    });

    it("leaves out the groups that visible doesn't keep, before paging", () => {
      const store = storeOf();

      expect(store.list({ offset: 0, limit: 1 }, { visible: ({ id }) => id === dev.id })).toEqual({
        data: [dev],
        pagination: { offset: 0, limit: 1, nextOffset: null },
      });
    });
  });

  describe("get", () => {
    it("returns a copy of a group", () => {
      const store = storeOf();
      valueOf(store.get(ops.id)).name = "changed";

      expect(valueOf(store.get(ops.id))).toEqual(ops);
    });

    it("answers an unknown id with 404", () => {
      expect(problemOf(storeOf().get(newId))).toMatchObject({
        status: 404,
        type: "https://pkgsilo/problems/group-not-found",
      });
    });
  });

  describe("create", () => {
    it("adds a group without members by the actor at the end of the list", () => {
      const store = storeOf();

      const created = valueOf(store.create({ name: "qa" }));

      const expected = {
        id: newId,
        name: "qa",
        createdBy: actorId,
        updatedBy: actorId,
        createdAt: at.toISOString(),
        updatedAt: at.toISOString(),
      };
      expect(created).toEqual(expected);
      expect(store.list(page).data.at(-1)).toEqual(expected);
      expect(valueOf(store.listMembers(newId, page)).data).toEqual([]);
    });

    it("answers a taken name with 409, case-sensitively", () => {
      const store = storeOf();

      expect(problemOf(store.create({ name: "ops" }))).toMatchObject({
        status: 409,
        type: "https://pkgsilo/problems/group-name-taken",
      });
      expect(store.create({ name: "Ops" }).ok).toBe(true);
    });

    it.each([
      ["a missing name", {}],
      ["an empty name", { name: "" }],
      ["a blank name", { name: "   " }],
      ["a name with a line break", { name: "a\nb" }],
      ["a name that is too long", { name: "x".repeat(129) }],
    ])("rejects %s with 422", (_, body) => {
      const problem = problemOf(storeOf().create(body));

      expect(problem).toMatchObject({
        status: 422,
        type: "https://pkgsilo/problems/invalid-body",
        errors: [{ pointer: "#/name" }],
      });
    });

    it("takes a name of 128 characters", () => {
      expect(storeOf().create({ name: "x".repeat(128) }).ok).toBe(true);
    });

    it("rejects a name that isn't a string with 400", () => {
      expect(problemOf(storeOf().create({ name: 42 })).status).toBe(400);
    });
  });

  describe("replace", () => {
    it("sets the name, as the actor", () => {
      const store = storeOf();

      const replaced = valueOf(store.replace(ops.id, { name: "operations" }));

      expect(replaced).toEqual({
        ...ops,
        name: "operations",
        updatedBy: actorId,
        updatedAt: at.toISOString(),
      });
      expect(valueOf(store.get(ops.id))).toEqual(replaced);
    });

    it("requires the name", () => {
      expect(problemOf(storeOf().replace(ops.id, {})).status).toBe(422);
    });

    it("keeps a group's own name, and rejects another's", () => {
      const store = storeOf();

      expect(store.replace(ops.id, { name: "ops" }).ok).toBe(true);
      expect(problemOf(store.replace(ops.id, { name: "dev" })).status).toBe(409);
    });

    it("answers an unknown id with 404", () => {
      expect(problemOf(storeOf().replace(newId, { name: "new" })).status).toBe(404);
    });
  });

  describe("patch", () => {
    it("changes the name that the patch sets", () => {
      expect(valueOf(storeOf().patch(ops.id, { name: "operations" }))).toEqual({
        ...ops,
        name: "operations",
        updatedBy: actorId,
        updatedAt: at.toISOString(),
      });
    });

    it("changes nothing without a name", () => {
      expect(valueOf(storeOf().patch(ops.id, {}))).toEqual(ops);
    });

    it("rejects a null, which would remove the name", () => {
      expect(problemOf(storeOf().patch(ops.id, { name: null }))).toMatchObject({
        status: 422,
        errors: [{ pointer: "#/name", detail: "cannot be blank" }],
      });
    });

    it("answers a taken name with 409 and keeps the group", () => {
      const store = storeOf();

      expect(problemOf(store.patch(ops.id, { name: "dev" })).status).toBe(409);
      expect(valueOf(store.get(ops.id))).toEqual(ops);
    });

    it("answers an unknown id with 404", () => {
      expect(problemOf(storeOf().patch(newId, { name: "new" })).status).toBe(404);
    });
  });

  describe("remove", () => {
    it("deletes a group with its memberships, which frees its name", () => {
      const store = storeOf();

      expect(store.remove(ops.id).ok).toBe(true);
      expect(problemOf(store.get(ops.id)).status).toBe(404);
      expect(store.list(page, { member: identityId }).data).toEqual([]);
      expect(store.create({ name: "ops" }).ok).toBe(true);
      expect(valueOf(store.listMembers(newId, page)).data).toEqual([]);
    });

    it("answers an unknown id with 404", () => {
      expect(problemOf(storeOf().remove(newId)).status).toBe(404);
    });
  });

  describe("members", () => {
    it("lists a group's members in the order they were added, paged", () => {
      const store = storeOf();
      store.addMember(ops.id, otherIdentityId);

      expect(valueOf(store.listMembers(ops.id, { offset: 0, limit: 1 }))).toEqual({
        data: [{ identityId, createdBy: pkgsiloId, createdAt: membership.createdAt }],
        pagination: { offset: 0, limit: 1, nextOffset: 1 },
      });
      expect(valueOf(store.listMembers(ops.id, { offset: 1, limit: 1 })).data).toEqual([
        { identityId: otherIdentityId, createdBy: actorId, createdAt: at.toISOString() },
      ]);
    });

    it("adds a member once, keeping who added it first", () => {
      const store = storeOf();

      expect(store.addMember(ops.id, identityId).ok).toBe(true);

      expect(valueOf(store.listMembers(ops.id, page)).data).toEqual([
        { identityId, createdBy: pkgsiloId, createdAt: membership.createdAt },
      ]);
    });

    it("removes a member, and answers one that isn't with 404", () => {
      const store = storeOf();

      expect(store.removeMember(ops.id, identityId).ok).toBe(true);
      expect(valueOf(store.listMembers(ops.id, page)).data).toEqual([]);
      expect(problemOf(store.removeMember(ops.id, identityId))).toMatchObject({
        status: 404,
        type: "https://pkgsilo/problems/member-not-found",
      });
    });

    it("answers an unknown group with 404", () => {
      const store = storeOf();

      expect(problemOf(store.listMembers(newId, page)).type).toBe(
        "https://pkgsilo/problems/group-not-found",
      );
      expect(problemOf(store.addMember(newId, identityId)).status).toBe(404);
      expect(problemOf(store.removeMember(newId, identityId)).type).toBe(
        "https://pkgsilo/problems/group-not-found",
      );
    });

    it("drops the memberships of a deleted identity", () => {
      const store = storeOf();
      store.addMember(dev.id, identityId);

      store.removeIdentity(identityId);

      expect(store.list(page, { member: identityId }).data).toEqual([]);
      expect(valueOf(store.listMembers(ops.id, page)).data).toEqual([]);
    });
  });

  it("keeps a store's changes from the others", () => {
    const first = storeOf();
    const second = storeOf();

    first.remove(ops.id);
    first.removeIdentity(identityId);

    expect(second.get(ops.id).ok).toBe(true);
    expect(valueOf(second.listMembers(ops.id, page)).data).toHaveLength(1);
  });
});
