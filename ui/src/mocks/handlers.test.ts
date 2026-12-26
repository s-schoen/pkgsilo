import { beforeEach, describe, expect, it } from "vitest";

import { listAPIKeys } from "@/api/gen/client/api-keys/api-keys.ts";
import { listGroupMembers, listGroups } from "@/api/gen/client/groups/groups.ts";
import {
  deleteIdentity,
  listIdentities,
  patchIdentity,
} from "@/api/gen/client/identities/identities.ts";
import {
  deleteSession,
  listSessions,
} from "@/api/gen/client/identity-sessions/identity-sessions.ts";
import { getPackageOverview } from "@/api/gen/client/package-overview/package-overview.ts";
import {
  deletePackage,
  publishPackage,
  uploadPackage,
} from "@/api/gen/client/packages/packages.ts";
import { getPassword, setPassword } from "@/api/gen/client/passwords/passwords.ts";
import { listPermissions } from "@/api/gen/client/permissions/permissions.ts";
import { listPolicies } from "@/api/gen/client/policies/policies.ts";
import { listRepositories, patchRepository } from "@/api/gen/client/repositories/repositories.ts";
import {
  createSession,
  deleteCurrentSession,
  getCurrentSession,
} from "@/api/gen/client/sessions/sessions.ts";
import { deleteSigningKey, listSigningKeys } from "@/api/gen/client/signing-keys/signing-keys.ts";
import { allActions } from "@/mocks/actions.ts";
import { fixedPassword } from "@/mocks/credentials-data.ts";
import { fixedGroups } from "@/mocks/groups-data.ts";
import { createHandlers } from "@/mocks/handlers.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedPackages } from "@/mocks/packages-data.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

async function signInAs(username: string) {
  await deleteCurrentSession();
  return createSession({ username, password: "anything" });
}

async function permissions(owner?: string) {
  const response = await listPermissions("me", owner === undefined ? undefined : { owner });
  return response.data.data.allowedActions;
}

// The actions in the policies' read group: the reads, and downloading packages.
const reads = allActions.filter(
  (action) => action.split(":")[1]?.startsWith("read") || action === "package:download",
);

// The mock API of `task ui:dev:mock` as a whole: its session and personas.
describe("createHandlers", () => {
  beforeEach(() => {
    server.use(...createHandlers());
  });

  it("starts signed in as the admin, who may do everything", async () => {
    const session = await getCurrentSession();

    expect(session.data.data.identityId).toBe(adminId);
    expect(await permissions()).toEqual(allActions);
    expect(await permissions()).toEqual(
      expect.arrayContaining([
        "signingkey:create:name",
        "signingkey:create:description",
        "signingkey:create:userIds",
        "signingkey:create:expiresAt",
      ]),
    );
    expect(await permissions("me")).toEqual(
      allActions.filter(
        (action) => action.startsWith("apikey:create:") || action.startsWith("password:"),
      ),
    );
  });

  it("answers 401 to everything once signed out, but a sign-in", async () => {
    await deleteCurrentSession();

    expect((await errorOf(getCurrentSession())).status).toBe(401);
    expect((await errorOf(listIdentities())).status).toBe(401);
    expect((await errorOf(listPermissions("me"))).status).toBe(401);
    expect((await createSession({ username: "admin", password: "x" })).status).toBe(201);
    expect((await getCurrentSession()).data.data.identityId).toBe(adminId);
  });

  it("answers 401 to the sign-in of a username that isn't a persona", async () => {
    expect((await errorOf(signInAs("grace.hopper"))).status).toBe(401);
    expect((await errorOf(getCurrentSession())).status).toBe(401);
  });

  it("signs in as the reader, who may only read, and pull repositories", async () => {
    const session = await signInAs("reader");

    expect(session.data.data.identityId).toBe(readerId);
    expect(await permissions()).toEqual(
      allActions.filter((action) => reads.includes(action) || action === "repository:pull"),
    );
    expect(await permissions("me")).toEqual(["password:read", "password:read:setAt"]);
    expect((await errorOf(patchIdentity(readerId, { displayName: "Me" }))).status).toBe(403);
  });

  it("signs in as self, who may edit only its own identity", async () => {
    const session = await signInAs("self");

    expect(session.data.data.identityId).toBe(selfId);
    expect(await permissions()).toEqual(
      allActions.filter(
        (action) =>
          reads.includes(action) ||
          action === "identity:update:username" ||
          action === "identity:update:displayName" ||
          action === "identity:update:disabled" ||
          action === "password:change" ||
          action === "apikey:create:name" ||
          action === "apikey:create:expiresAt" ||
          action === "apikey:delete" ||
          action === "session:delete",
      ),
    );
    expect(await permissions("me")).toEqual([
      "apikey:create:name",
      "apikey:create:expiresAt",
      "password:read",
      "password:change",
      "password:read:setAt",
    ]);
    expect(await permissions(adminId)).toEqual(["password:read", "password:read:setAt"]);
    const identities = (await listIdentities({ offset: 0, limit: 100 })).data.data;
    expect(identities.find(({ id }) => id === selfId)?.allowedActions).toEqual([
      "identity:update:username",
      "identity:update:displayName",
      "identity:update:disabled",
    ]);
    expect(identities.find(({ id }) => id === adminId)?.allowedActions).toEqual([]);
  });

  it("signs out a disabled identity, which can't sign in until it's enabled", async () => {
    await signInAs("self");
    await patchIdentity("me", { disabled: true });

    expect((await errorOf(getCurrentSession())).status).toBe(401);
    expect((await errorOf(createSession({ username: "self", password: "x" }))).status).toBe(401);

    await createSession({ username: "admin", password: "x" });
    await patchIdentity(selfId, { disabled: false });
    expect((await signInAs("self")).status).toBe(201);
  });

  it("serves the credentials, and signs out when the signed-in identity's password is set", async () => {
    await signInAs("self");

    expect((await listAPIKeys("me")).data.data.length).toBeGreaterThan(0);
    expect((await getPassword("me")).data.data.allowedActions).toEqual(["password:change"]);
    await setPassword("me", { newPassword: "new", currentPassword: fixedPassword });

    expect((await errorOf(getCurrentSession())).status).toBe(401);
    expect((await createSession({ username: "self", password: "new" })).status).toBe(201);
  });

  it("lists the current session among each persona's, and signs out once it's ended", async () => {
    for (const persona of ["admin", "reader", "self"]) {
      await createSession({ username: persona, password: "x" });
      const { id } = (await getCurrentSession()).data.data;
      const sessions = (await listSessions("me")).data.data;

      expect(sessions.length).toBeGreaterThan(1);
      expect(sessions.map((session) => session.id)).toContain(id);
    }
    const { id } = (await getCurrentSession()).data.data;
    await deleteSession("me", id);

    expect((await errorOf(getCurrentSession())).status).toBe(401);
  });

  it("ends the sessions of an identity that's disabled or gets a new password", async () => {
    expect((await listSessions(selfId)).data.data).not.toEqual([]);
    await patchIdentity(selfId, { disabled: true });
    expect((await listSessions(selfId)).data.data).toEqual([]);

    expect((await listSessions(readerId)).data.data).not.toEqual([]);
    await setPassword(readerId, { newPassword: "new" });
    expect((await listSessions(readerId)).data.data).toEqual([]);
  });

  it("serves the fixed groups, and drops a deleted identity's memberships", async () => {
    const readerGroups = await listGroups({ member: readerId });
    const [group] = readerGroups.data.data;

    expect(fixedGroups.map(({ id }) => id)).toContain(group.id);
    expect(group.allowedActions).toContain("group:delete");
    await deleteIdentity(readerId);

    expect((await listGroups({ member: readerId })).data.data).toEqual([]);
    const members = await listGroupMembers(group.id);
    expect(members.data.data.map(({ identityId }) => identityId)).not.toContain(readerId);
  });

  it("serves the fixed policies, with the actions of the persona", async () => {
    const asAdmin = (await listPolicies()).data.data;

    expect(asAdmin.map(({ id }) => id)).toEqual(fixedPolicies.map(({ id }) => id));
    expect(asAdmin[0].allowedActions).toEqual([
      "policy:delete",
      "policy:update:name",
      "policy:update:source",
    ]);
    await signInAs("reader");

    expect((await listPolicies()).data.data[0].allowedActions).toEqual([]);
  });

  it("serves the fixed repositories, with the actions of the persona", async () => {
    const asAdmin = (await listRepositories()).data.data;

    expect(asAdmin.map(({ id }) => id)).toEqual(fixedRepositories.map(({ id }) => id));
    expect(asAdmin[0].allowedActions).toEqual([
      "repository:delete",
      "repository:update:description",
      "repository:update:signingKeyId",
      "repository:readDistributions",
      "repository:createDistribution",
      "repository:updateDistribution",
      "repository:deleteDistribution",
      "repository:pull",
    ]);
    await signInAs("reader");

    expect((await listRepositories()).data.data[0].allowedActions).toEqual([
      "repository:readDistributions",
      "repository:pull",
    ]);
    await signInAs("self");

    expect((await listRepositories()).data.data[0].allowedActions).toEqual([
      "repository:readDistributions",
    ]);
  });

  it("answers the package overview from the repositories and packages, to each persona", async () => {
    const overview = async () => (await getPackageOverview()).data.data;
    const numbersOf = async (id: string) =>
      (await overview()).repositories?.find(({ repositoryId }) => repositoryId === id);
    const [internal] = fixedRepositories;
    const own = fixedPackages.filter(({ repositoryId }) => repositoryId === internal.id);
    const size = own.reduce((sum, pkg) => sum + pkg.size, 0);

    const asAdmin = await overview();
    expect(asAdmin.repositories?.map(({ repositoryId }) => repositoryId)).toEqual(
      fixedRepositories.map(({ id }) => id),
    );
    expect(await numbersOf(internal.id)).toEqual({
      repositoryId: internal.id,
      packages: own.length,
      size,
      unpublished: 1,
    });

    const { id } = (await uploadPackage(internal.id, new Blob(["12345"]))).data.data;
    expect(await numbersOf(internal.id)).toMatchObject({
      packages: own.length + 1,
      size: size + 5,
      unpublished: 2,
    });
    expect((await overview()).latest?.[0].id).toBe(id);
    await publishPackage(internal.id, id, "trixie");
    expect(await numbersOf(internal.id)).toMatchObject({ unpublished: 1 });
    await deletePackage(internal.id, id);
    expect(await overview()).toEqual(asAdmin);

    for (const persona of ["reader", "self"]) {
      await signInAs(persona);
      expect(await overview()).toEqual(asAdmin);
    }
    await deleteCurrentSession();
    expect((await errorOf(getPackageOverview())).status).toBe(401);
  });

  it("serves the fixed signing keys, with the actions of the persona", async () => {
    const asAdmin = (await listSigningKeys()).data.data;

    expect(asAdmin.map(({ id }) => id)).toEqual(fixedSigningKeys.map(({ id }) => id));
    expect(asAdmin[0].allowedActions).toEqual([
      "signingkey:delete",
      "signingkey:update:name",
      "signingkey:update:description",
      "signingkey:update:expiresAt",
      "signingkey:export",
      "signingkey:use",
    ]);
    await signInAs("reader");

    expect((await listSigningKeys()).data.data[0].allowedActions).toEqual([]);
    expect(await permissions()).not.toContain("signingkey:create:name");
  });

  it("deletes a signing key only once no repository links it", async () => {
    const [releases] = fixedSigningKeys;
    const linking = fixedRepositories.filter(({ signingKeyId }) => signingKeyId === releases.id);

    expect(await errorOf(deleteSigningKey(releases.id))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/signing-key-in-use" },
    });
    for (const { id } of linking) {
      await patchRepository(id, { signingKeyId: null });
    }

    expect((await deleteSigningKey(releases.id)).status).toBe(204);
    expect(
      await errorOf(patchRepository(linking[0].id, { signingKeyId: releases.id })),
    ).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/signing-key-not-found" },
    });
  });

  it("lists only the actor's own permissions", async () => {
    expect((await listPermissions(adminId)).status).toBe(200);
    expect((await errorOf(listPermissions(readerId))).status).toBe(403);
    expect(await errorOf(listPermissions("00000000-0000-4000-8000-0000000000ff"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/identity-not-found" },
    });
    expect(
      await errorOf(listPermissions("me", { owner: "00000000-0000-4000-8000-0000000000ff" })),
    ).toMatchObject({ status: 404 });
  });
});
