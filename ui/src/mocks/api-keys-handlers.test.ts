import { describe, expect, it } from "vitest";

import {
  createAPIKey,
  deleteAPIKey,
  getAPIKey,
  listAPIKeys,
} from "@/api/gen/client/api-keys/api-keys.ts";
import { createAPIKeysHandlers } from "@/mocks/api-keys-handlers.ts";
import { createAPIKeysStore } from "@/mocks/api-keys-store.ts";
import { fixedAPIKeys } from "@/mocks/credentials-data.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { createIdentitiesStore } from "@/mocks/identities-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";
const inAWeek = () => new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString();

// Serves the fixed API keys to actor.
function serveAs(actor: Actor) {
  const identities = createIdentitiesStore({ actorId: () => actor.id });
  server.use(...createAPIKeysHandlers(createAPIKeysStore(), identities, () => actor));
}

// The fixed keys of the identity with this id.
const keysOf = (identityId: string) =>
  fixedAPIKeys(new Date()).filter((key) => key.identityId === identityId);

const apiKeyNotFound = {
  status: 404,
  info: {
    type: "https://pkgsilo/problems/api-key-not-found",
    title: "API key not found",
    status: 404,
    detail: "The identity has no API key with this ID.",
  },
};

const forbidden = {
  status: 403,
  info: {
    type: "about:blank",
    title: "Forbidden",
    status: 403,
    detail: "The policies do not allow this action on the API key.",
  },
};

// The handlers over the fixed API keys, through the generated client, as the UI calls them.
describe("createAPIKeysHandlers for the admin", () => {
  it("lists an identity's keys in pages, oldest first, with the actions the admin may do", async () => {
    serveAs(admin);
    const fixed = keysOf(adminId);

    const first = await listAPIKeys("me", { offset: 0, limit: 2 });
    const all = await listAPIKeys(adminId);

    expect(first.data.data.map(({ id }) => id)).toEqual(fixed.slice(0, 2).map(({ id }) => id));
    expect(first.data.pagination).toEqual({ offset: 0, limit: 2, nextOffset: 2 });
    expect(all.data.data).toHaveLength(fixed.length);
    expect(all.data.pagination).toMatchObject({ offset: 0, limit: 50, nextOffset: null });
    expect(all.data.data[0]).toMatchObject({
      identityId: adminId,
      name: fixed[0]?.name,
      keySuffix: fixed[0]?.keySuffix,
      allowedActions: ["apikey:delete"],
    });
  });

  it("answers an unknown identity with 404, and an invalid page with 400", async () => {
    serveAs(admin);

    expect(await errorOf(listAPIKeys(unknownId))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/identity-not-found" },
    });
    expect((await errorOf(listAPIKeys(adminId, { limit: 101 }))).status).toBe(400);
  });

  it("creates a key with its one-time key and Location, which later requests find", async () => {
    serveAs(admin);
    const expiresAt = inAWeek();

    const created = await createAPIKey(selfId, { name: "Deploy", expiresAt });

    expect(created.status).toBe(201);
    const { id, key, ...rest } = created.data.data;
    expect(key).toMatch(/^psk_[A-Z2-7]{52}$/);
    expect(created.headers.get("Location")).toBe(`/api/v1/identities/${selfId}/api-keys/${id}`);
    expect(created.headers.get("Cache-Control")).toBe("no-store");
    expect(rest).toMatchObject({
      identityId: selfId,
      name: "Deploy",
      keySuffix: key?.slice(-4),
      expiresAt: new Date(expiresAt).toISOString(),
      lastUsedAt: null,
      createdBy: adminId,
      allowedActions: ["apikey:delete"],
    });
    const fetched = await getAPIKey(selfId, id);
    expect(fetched.data.data).not.toHaveProperty("key");
    expect(fetched.data.data.name).toBe("Deploy");
    expect((await listAPIKeys(selfId)).data.data.at(-1)?.id).toBe(id);
  });

  it("answers an invalid body with 422", async () => {
    serveAs(admin);

    expect(
      await errorOf(createAPIKey(adminId, { name: "", expiresAt: "2020-01-01T00:00:00Z" })),
    ).toMatchObject({
      status: 422,
      info: {
        type: "https://pkgsilo/problems/invalid-body",
        errors: [
          { pointer: "#/name", detail: "cannot be blank" },
          { pointer: "#/expiresAt", detail: "must be in the future" },
        ],
      },
    });
  });

  it("deletes a key, which then answers 404", async () => {
    serveAs(admin);
    const [key] = keysOf(readerId);

    expect((await deleteAPIKey(readerId, key.id)).status).toBe(204);
    expect(await errorOf(getAPIKey(readerId, key.id))).toMatchObject(apiKeyNotFound);
    expect(await errorOf(deleteAPIKey(readerId, key.id))).toMatchObject(apiKeyNotFound);
  });

  it("answers a key of another identity like a missing one", async () => {
    serveAs(admin);
    const [key] = keysOf(readerId);

    expect(await errorOf(getAPIKey(adminId, key.id))).toMatchObject(apiKeyNotFound);
  });
});

describe("createAPIKeysHandlers for the reader", () => {
  it("reads keys, but may do nothing to them", async () => {
    serveAs(reader);
    const [key] = keysOf(readerId);

    const listed = await listAPIKeys("me");

    expect(listed.data.data.map(({ allowedActions }) => allowedActions)).toEqual([[]]);
    expect(await errorOf(deleteAPIKey(readerId, key.id))).toMatchObject(forbidden);
    expect(await errorOf(createAPIKey("me", { name: "Mine", expiresAt: inAWeek() }))).toMatchObject(
      {
        status: 403,
        info: {
          type: "https://pkgsilo/problems/fields-denied",
          errors: [{ pointer: "#/name" }, { pointer: "#/expiresAt" }],
        },
      },
    );
  });
});

describe("createAPIKeysHandlers for self", () => {
  it("creates and deletes only its own keys", async () => {
    serveAs(self);
    const [adminKey] = keysOf(adminId);

    const created = await createAPIKey("me", { name: "Mine" });

    expect(created.data.data).toMatchObject({ createdBy: selfId, expiresAt: null });
    expect((await deleteAPIKey(selfId, created.data.data.id)).status).toBe(204);
    expect((await getAPIKey(adminId, adminKey.id)).data.data.allowedActions).toEqual([]);
    expect(await errorOf(deleteAPIKey(adminId, adminKey.id))).toMatchObject(forbidden);
    expect(await errorOf(createAPIKey(adminId, { name: "Theirs" }))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied", errors: [{ pointer: "#/name" }] },
    });
  });
});
