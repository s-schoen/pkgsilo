import { describe, expect, it } from "vitest";

import { createAPIKeysStore } from "@/mocks/api-keys-store.ts";
import { fixedAPIKeys } from "@/mocks/credentials-data.ts";
import { adminId, fixedIdentities, readerId, selfId } from "@/mocks/identities-data.ts";

import type { APIKeyRecord } from "@/mocks/credentials-data.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const now = new Date("2026-11-26T12:00:00Z");
const identityId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const newKey = "psk_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRST";

const laptop: APIKeyRecord = {
  id: "00000000-0000-4000-8000-0000000000c1",
  identityId,
  name: "Laptop",
  keySuffix: "WXYZ",
  expiresAt: null,
  lastUsedAt: null,
  createdBy: identityId,
  createdAt: "2026-11-01T00:00:00Z",
};

function storeOf(keys: Array<APIKeyRecord> = [laptop]) {
  return createAPIKeysStore({ keys, now: () => now, newId: () => newId, newKey: () => newKey });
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

describe("fixedAPIKeys", () => {
  const keys = fixedAPIKeys(now);
  const at = (time: string | null) => (time === null ? undefined : new Date(time).getTime());

  it("gives the personas keys, and some identities none", () => {
    const owners = new Set(keys.map((key) => key.identityId));

    expect(owners).toContain(adminId);
    expect(owners).toContain(readerId);
    expect(owners).toContain(selfId);
    expect(owners.size).toBeLessThan(fixedIdentities.length);
    for (const owner of owners) {
      expect(fixedIdentities.map(({ id }) => id)).toContain(owner);
    }
  });

  it("holds unique keys in the order of creation, some expired, some never used", () => {
    expect(new Set(keys.map(({ id }) => id)).size).toBe(keys.length);
    expect(keys.map(({ createdAt }) => createdAt)).toEqual(
      keys.map(({ createdAt }) => createdAt).toSorted(),
    );
    expect(keys.some(({ expiresAt }) => (at(expiresAt) ?? Infinity) < now.getTime())).toBe(true);
    expect(keys.some(({ expiresAt }) => expiresAt === null)).toBe(true);
    expect(keys.some(({ lastUsedAt }) => lastUsedAt === null)).toBe(true);
    for (const key of keys) {
      expect(key.keySuffix).toMatch(/^[A-Z0-9]{4}$/);
      expect(new Date(key.createdAt).getTime()).toBeLessThan(now.getTime());
    }
  });
});

describe("createAPIKeysStore", () => {
  it("lists and gets an identity's keys only", () => {
    const store = storeOf();

    expect(store.list(identityId)).toEqual([laptop]);
    expect(store.list(adminId)).toEqual([]);
    expect(store.get(identityId, laptop.id)).toEqual(laptop);
    expect(store.get(adminId, laptop.id)).toBeUndefined();
  });

  it("creates a key with its one-time key, last in the list", () => {
    const store = storeOf();

    const created = valueOf(
      store.create(identityId, { name: "CI", expiresAt: "2027-01-01T00:00:00Z" }, adminId),
    );

    expect(created).toEqual({
      key: newKey,
      record: {
        id: newId,
        identityId,
        name: "CI",
        keySuffix: "QRST",
        expiresAt: "2027-01-01T00:00:00.000Z",
        lastUsedAt: null,
        createdBy: adminId,
        createdAt: now.toISOString(),
      },
    });
    expect(store.list(identityId).map(({ id }) => id)).toEqual([laptop.id, newId]);
  });

  it("creates a key that never expires without expiresAt, or with null", () => {
    const store = storeOf([]);

    expect(valueOf(store.create(identityId, { name: "A" }, identityId)).record.expiresAt).toBe(
      null,
    );
    expect(
      valueOf(store.create(identityId, { name: "B", expiresAt: null }, identityId)).record
        .expiresAt,
    ).toBe(null);
  });

  it("generates a key of the API's form by default", () => {
    const store = createAPIKeysStore({ keys: [] });

    const { key, record } = valueOf(store.create(identityId, { name: "A" }, identityId));

    expect(key).toMatch(/^psk_[A-Z2-7]{52}$/);
    expect(record.keySuffix).toBe(key.slice(-4));
  });

  it("answers an invalid name or a past expiry with 422 and their pointers", () => {
    const store = storeOf();

    const problem = problemOf(
      store.create(identityId, { name: " ", expiresAt: "2026-01-01T00:00:00Z" }, identityId),
    );

    expect(problem).toMatchObject({ type: "https://pkgsilo/problems/invalid-body", status: 422 });
    expect(problem.errors).toEqual([
      { pointer: "#/name", detail: "must not be blank" },
      { pointer: "#/expiresAt", detail: "must be in the future" },
    ]);
    expect(store.check({})).toMatchObject({
      errors: [{ pointer: "#/name", detail: "cannot be blank" }],
    });
    expect(store.check({ name: "ok" })).toBeUndefined();
    expect(store.list(identityId)).toEqual([laptop]);
  });

  it("answers members of the wrong type with 400", () => {
    const store = storeOf();

    expect(problemOf(store.create(identityId, { name: 1 }, identityId)).status).toBe(400);
    expect(store.check({ name: "A", expiresAt: "tomorrow" })?.status).toBe(400);
  });

  it("removes a key of its identity once", () => {
    const store = storeOf();

    expect(store.remove(adminId, laptop.id)).toBe(false);
    expect(store.remove(identityId, laptop.id)).toBe(true);
    expect(store.remove(identityId, laptop.id)).toBe(false);
    expect(store.list(identityId)).toEqual([]);
  });
});
