import { beforeEach, describe, expect, it } from "vitest";

import {
  deleteSigningKey,
  exportSigningKey,
  generateSigningKey,
  getSigningKey,
  importSigningKey,
  listSigningKeys,
  patchSigningKey,
  replaceSigningKey,
} from "@/api/gen/client/signing-keys/signing-keys.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";
import { createSigningKeysHandlers } from "@/mocks/signing-keys-handlers.ts";
import { createSigningKeysStore } from "@/mocks/signing-keys-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { Actor } from "@/mocks/personas.ts";
import type { SigningKeyRecord } from "@/mocks/signing-keys-data.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";
const [releases, legacy, expired] = fixedSigningKeys;

const everySigningKeyAction = [
  "signingkey:delete",
  "signingkey:update:name",
  "signingkey:update:description",
  "signingkey:update:expiresAt",
  "signingkey:export",
  "signingkey:use",
];

const privateKey =
  "-----BEGIN PGP PRIVATE KEY BLOCK-----\n\nlQdGBGVa\n-----END PGP PRIVATE KEY BLOCK-----\n";

// The key as the API answers it to actor: without its private key, with the actions.
function responseOf(key: SigningKeyRecord, allowedActions: Array<string>) {
  const response: Partial<SigningKeyRecord> = { ...key };
  delete response.privateKey;
  return { ...response, allowedActions };
}

// Serves the fixed signing keys to actor, of which the repositories link those that the fixed
// repositories link.
function serveAs(actor: Actor) {
  const linked = new Set(fixedRepositories.map(({ signingKeyId }) => signingKeyId));
  server.use(
    ...createSigningKeysHandlers(
      createSigningKeysStore({ actorId: () => actor.id, isLinked: (id) => linked.has(id) }),
      () => actor,
    ),
  );
}

// The handlers over a store of the fixed signing keys, through the generated client, as the UI
// calls them.
describe("createSigningKeysHandlers", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("lists a page in the collection envelope, with the actions that the admin may do", async () => {
    const response = await listSigningKeys({ offset: 0, limit: 2 });

    expect(response.status).toBe(200);
    expect(response.data.data).toEqual(
      fixedSigningKeys.slice(0, 2).map((key) => responseOf(key, everySigningKeyAction)),
    );
    expect(response.data.pagination).toEqual({ offset: 0, limit: 2, nextOffset: 2 });
  });

  it("finds a key by its exact name", async () => {
    expect((await listSigningKeys({ name: "legacy" })).data.data.map(({ id }) => id)).toEqual([
      legacy.id,
    ]);
    expect((await listSigningKeys({ name: "leg" })).data.data).toEqual([]);
  });

  it("generates a key with its Location, which later requests find", async () => {
    const created = await generateSigningKey({
      name: "nightly",
      description: "Nightly builds",
      userName: "Example Nightly",
      userEmail: "nightly@example.org",
    });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(`/api/v1/signing-keys/${id}`);
    expect(created.data.data).toMatchObject({
      name: "nightly",
      algorithm: "rsa4096",
      userIds: ["Example Nightly <nightly@example.org>"],
      origin: "generated",
      createdBy: adminId,
      allowedActions: everySigningKeyAction,
    });
    expect((await getSigningKey(id)).data.data).toEqual(created.data.data);
  });

  it("imports a key with its Location in the collection, and refuses it a second time", async () => {
    const created = await importSigningKey({ name: "imported", privateKey, passphrase: "secret" });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(`/api/v1/signing-keys/${id}`);
    expect(created.data.data).toMatchObject({ origin: "imported", expiresAt: null });
    expect((await exportSigningKey(id)).data.data.privateKey).toBe(privateKey);
    expect(await errorOf(importSigningKey({ name: "again", privateKey }))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/signing-key-exists" },
    });
  });

  it("answers the problems of a generation and an import", async () => {
    expect(await errorOf(generateSigningKey({ name: "legacy", userName: "N" }))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/signing-key-name-taken" },
    });
    expect(await errorOf(generateSigningKey({ name: "Bad", userName: "N" }))).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-body", errors: [{ pointer: "#/name" }] },
    });
    expect(await errorOf(importSigningKey({ name: "k", privateKey: "not armored" }))).toMatchObject(
      {
        status: 422,
        info: { type: "https://pkgsilo/problems/invalid-signing-key" },
      },
    );
  });

  it("patches and replaces the fields, the expiry included", async () => {
    const patched = await patchSigningKey(expired.id, { expiresAt: "2099-01-01T00:00:00Z" });
    expect(patched.data.data).toMatchObject({
      fingerprint: expired.fingerprint,
      expiresAt: "2099-01-01T00:00:00Z",
      updatedBy: adminId,
    });

    const replaced = await replaceSigningKey(legacy.id, { name: "archive" });
    expect(replaced.data.data).toMatchObject({ name: "archive", description: "", expiresAt: null });
    expect((await getSigningKey(legacy.id)).data.data.name).toBe("archive");

    expect(
      await errorOf(patchSigningKey(legacy.id, { expiresAt: "2020-01-01T00:00:00Z" })),
    ).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-body", errors: [{ pointer: "#/expiresAt" }] },
    });
  });

  it("answers a missing key with 404", async () => {
    for (const request of [
      getSigningKey(unknownId),
      getSigningKey("not-a-uuid"),
      patchSigningKey(unknownId, { description: "x" }),
      replaceSigningKey(unknownId, { name: "x" }),
      deleteSigningKey(unknownId),
      exportSigningKey(unknownId),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/signing-key-not-found" },
      });
    }
  });

  it("deletes a key, but answers one that a repository links with 409", async () => {
    expect(await errorOf(deleteSigningKey(releases.id))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/signing-key-in-use" },
    });

    expect((await deleteSigningKey(legacy.id)).status).toBe(204);
    expect((await errorOf(getSigningKey(legacy.id))).status).toBe(404);
  });

  it("exports the private key, which no other answer holds, uncached", async () => {
    const exported = await exportSigningKey(releases.id);

    expect(exported.status).toBe(200);
    expect(exported.data.data).toEqual({ privateKey: releases.privateKey });
    expect(exported.headers.get("Cache-Control")).toBe("no-store");
    expect((await getSigningKey(releases.id)).data.data).not.toHaveProperty("privateKey");
  });
});

describe("createSigningKeysHandlers for the reader and self", () => {
  it.each([reader, self])("allows only reading, to $persona", async (actor) => {
    serveAs(actor);

    const response = await listSigningKeys({ offset: 0, limit: 100 });

    expect(response.data.data).toEqual(fixedSigningKeys.map((key) => responseOf(key, [])));
    expect((await getSigningKey(releases.id)).data.data.publicKey).toBe(releases.publicKey);
  });

  it.each([reader, self])("denies every write and the export, to $persona", async (actor) => {
    serveAs(actor);

    expect(
      await errorOf(
        generateSigningKey({ name: "k", description: "D", userName: "N", expiresAt: null }),
      ),
    ).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/name" }, { pointer: "#/description" }, { pointer: "#/userName" }],
      },
    });
    expect(await errorOf(importSigningKey({ name: "k", privateKey }))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied", errors: [{ pointer: "#/name" }] },
    });
    expect(await errorOf(patchSigningKey(releases.id, { expiresAt: null }))).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/expiresAt" }],
      },
    });
    expect(await errorOf(replaceSigningKey(releases.id, { name: "releases" }))).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/name" }, { pointer: "#/description" }, { pointer: "#/expiresAt" }],
      },
    });
    expect((await patchSigningKey(releases.id, {})).data.data.name).toBe(releases.name);
    for (const request of [deleteSigningKey(legacy.id), exportSigningKey(releases.id)]) {
      expect(await errorOf(request)).toMatchObject({ status: 403, info: { type: "about:blank" } });
    }
  });
});
