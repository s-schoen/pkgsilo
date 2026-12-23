import { beforeEach, describe, expect, it } from "vitest";

import {
  addGroupMember,
  createGroup,
  deleteGroup,
  getGroup,
  listGroupMembers,
  listGroups,
  patchGroup,
  removeGroupMember,
  replaceGroup,
} from "@/api/gen/client/groups/groups.ts";
import { fixedGroups, fixedMemberships } from "@/mocks/groups-data.ts";
import { createGroupsHandlers } from "@/mocks/groups-handlers.ts";
import { createGroupsStore } from "@/mocks/groups-store.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { createIdentitiesStore } from "@/mocks/identities-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";
const [administrators, maintainers] = fixedGroups;

// The fixed groups that the identity with this id is a member of, in their order.
function groupsOf(identityId: string) {
  return fixedGroups.filter(({ id }) =>
    fixedMemberships.some((m) => m.groupId === id && m.identityId === identityId),
  );
}

// Serves the fixed groups and identities to actor.
function serveAs(actor: Actor) {
  const actorId = () => actor.id;
  server.use(
    ...createGroupsHandlers(
      createGroupsStore({ actorId }),
      createIdentitiesStore({ actorId }),
      () => actor,
    ),
  );
}

const everyGroupAction = [
  "group:delete",
  "group:update:name",
  "group:readMembers",
  "group:addMember",
  "group:removeMember",
];

// The handlers over a store of the fixed groups, through the generated client, as the UI calls
// them.
describe("createGroupsHandlers", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("lists a page in the collection envelope, with the actions that the admin may do", async () => {
    const response = await listGroups({ offset: 0, limit: 3 });

    expect(response.status).toBe(200);
    expect(response.data.data).toEqual(
      fixedGroups.slice(0, 3).map((group) => ({ ...group, allowedActions: everyGroupAction })),
    );
    expect(response.data.pagination).toEqual({ offset: 0, limit: 3, nextOffset: 3 });
  });

  it("lists a member's groups, with me for the actor", async () => {
    const byId = await listGroups({ member: readerId });
    const byMe = await listGroups({ member: "me" });

    expect(byId.data.data.map(({ id }) => id)).toEqual(groupsOf(readerId).map(({ id }) => id));
    expect(byMe.data.data.map(({ id }) => id)).toEqual(groupsOf(adminId).map(({ id }) => id));
  });

  it("finds a group by its exact name, and only among a member's groups with both", async () => {
    const other = fixedGroups.find(({ id }) => !groupsOf(adminId).some((group) => group.id === id));

    const found = await listGroups({ name: maintainers.name });

    expect(found.data.data.map(({ id }) => id)).toEqual([maintainers.id]);
    expect((await listGroups({ name: "maintain" })).data.data).toEqual([]);
    expect((await listGroups({ name: "" })).data.data).toEqual([]);
    expect(
      (await listGroups({ name: administrators.name, member: "me" })).data.data.map(({ id }) => id),
    ).toEqual([administrators.id]);
    expect(other).toBeDefined();
    expect((await listGroups({ name: other?.name, member: "me" })).data.data).toEqual([]);
  });

  it("answers an unknown member with an empty page, and an invalid one with 400", async () => {
    expect((await listGroups({ member: unknownId })).data.data).toEqual([]);
    expect(await errorOf(listGroups({ member: "someone" }))).toMatchObject({
      status: 400,
      info: {
        type: "https://pkgsilo/problems/invalid-query",
        errors: [{ parameter: "member" }],
      },
    });
  });

  it("creates a group with its Location, which later requests find", async () => {
    const created = await createGroup({ name: "qa" });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(`/api/v1/groups/${id}`);
    expect((await getGroup(id)).data.data).toMatchObject({
      name: "qa",
      createdBy: adminId,
      allowedActions: everyGroupAction,
    });
  });

  it("answers a taken name with 409, and an invalid one with 422", async () => {
    expect(await errorOf(createGroup({ name: administrators.name ?? "" }))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/group-name-taken" },
    });
    expect(await errorOf(patchGroup(maintainers.id, { name: " " }))).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-body", errors: [{ pointer: "#/name" }] },
    });
  });

  it("patches and replaces a group", async () => {
    const patched = await patchGroup(maintainers.id, { name: "core" });
    const replaced = await replaceGroup(maintainers.id, { name: "core-team" });

    expect(patched.data.data).toMatchObject({ name: "core", updatedBy: adminId });
    expect(replaced.data.data.name).toBe("core-team");
    expect((await getGroup(maintainers.id)).data.data.name).toBe("core-team");
  });

  it("answers a missing group with 404", async () => {
    for (const request of [
      getGroup(unknownId),
      getGroup("not-a-uuid"),
      patchGroup(unknownId, { name: "x" }),
      deleteGroup(unknownId),
      listGroupMembers(unknownId),
      addGroupMember(unknownId, adminId),
      removeGroupMember(unknownId, adminId),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/group-not-found" },
      });
    }
  });

  it("deletes a group with its memberships", async () => {
    expect((await deleteGroup(administrators.id)).status).toBe(204);

    expect((await errorOf(getGroup(administrators.id))).status).toBe(404);
    expect((await listGroups({ member: "me" })).data.data.map(({ id }) => id)).not.toContain(
      administrators.id,
    );
  });

  it("lists, adds and removes members", async () => {
    const before = await listGroupMembers(maintainers.id);
    expect(before.data.data.map(({ identityId }) => identityId)).toEqual(
      fixedMemberships.filter((m) => m.groupId === maintainers.id).map((m) => m.identityId),
    );

    expect((await addGroupMember(maintainers.id, readerId)).status).toBe(204);
    expect((await addGroupMember(maintainers.id, readerId)).status).toBe(204);
    const added = await listGroupMembers(maintainers.id);
    expect(added.data.data.filter(({ identityId }) => identityId === readerId)).toEqual([
      { identityId: readerId, createdBy: adminId, createdAt: expect.any(String) as string },
    ]);

    expect((await removeGroupMember(maintainers.id, readerId)).status).toBe(204);
    expect((await listGroupMembers(maintainers.id)).data.data).toEqual(before.data.data);
  });

  it("answers an unknown identity on add and remove", async () => {
    expect(await errorOf(addGroupMember(maintainers.id, unknownId))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/identity-not-found" },
    });
    for (const identityId of [unknownId, readerId]) {
      expect(await errorOf(removeGroupMember(maintainers.id, identityId))).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/member-not-found" },
      });
    }
  });

  it("answers a body on add with 400", async () => {
    const response = await fetch(`/api/v1/groups/${maintainers.id}/members/${readerId}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });

    expect(response.status).toBe(400);
  });
});

describe("createGroupsHandlers for the reader and self", () => {
  it.each([reader, self])("allows only reading the members, to $persona", async (actor) => {
    serveAs(actor);

    const response = await listGroups({ offset: 0, limit: 100 });

    expect(response.data.data).toHaveLength(fixedGroups.length);
    expect(response.data.data.map(({ allowedActions }) => allowedActions)).toEqual(
      fixedGroups.map(() => ["group:readMembers"]),
    );
    expect((await listGroupMembers(maintainers.id)).status).toBe(200);
    expect((await listGroups({ member: "me" })).data.data.map(({ id }) => id)).toEqual(
      groupsOf(actor.id).map(({ id }) => id),
    );
  });

  it("denies every write", async () => {
    serveAs(reader);

    expect(await errorOf(createGroup({ name: "qa" }))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied", errors: [{ pointer: "#/name" }] },
    });
    expect(await errorOf(patchGroup(maintainers.id, { name: "x" }))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied" },
    });
    expect((await patchGroup(maintainers.id, {})).data.data.name).toBe(maintainers.name);
    for (const request of [
      deleteGroup(maintainers.id),
      addGroupMember(maintainers.id, readerId),
      removeGroupMember(maintainers.id, adminId),
    ]) {
      expect(await errorOf(request)).toMatchObject({ status: 403, info: { type: "about:blank" } });
    }
    expect((await getGroup(maintainers.id)).data.data.name).toBe(maintainers.name);
  });
});
