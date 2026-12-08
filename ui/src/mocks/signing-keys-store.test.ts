import { describe, expect, it } from "vitest";

import { adminId } from "@/mocks/identities-data.ts";
import { badRequest } from "@/mocks/problems.ts";
import { fixedSigningKeys, placeholderArmor } from "@/mocks/signing-keys-data.ts";
import { createSigningKeysStore } from "@/mocks/signing-keys-store.ts";

import type { StoreResult } from "@/mocks/problems.ts";
import type { SigningKeyRecord } from "@/mocks/signing-keys-data.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const unknownId = "00000000-0000-4000-8000-0000000000ff";
const at = new Date("2026-12-03T12:00:00.250Z");
const atSeconds = "2026-12-03T12:00:00Z";
const page = { offset: 0, limit: 10 };
const invalidBody = "https://pkgsilo/problems/invalid-body";

const releases: SigningKeyRecord = {
  id: "00000000-0000-4000-8000-000000000001",
  name: "releases",
  description: "Signs\n\nthe releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  algorithm: "rsa4096",
  userIds: ["Releases <releases@example.org>"],
  expiresAt: "2027-06-01T00:00:00Z",
  origin: "generated",
  publicKey: placeholderArmor("PUBLIC", "0123456789ABCDEF0123456789ABCDEF01234567"),
  privateKey: placeholderArmor("PRIVATE", "0123456789ABCDEF0123456789ABCDEF01234567"),
  createdBy: adminId,
  updatedBy: adminId,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};
const old: SigningKeyRecord = {
  ...releases,
  id: "00000000-0000-4000-8000-000000000002",
  name: "old",
  description: "",
  fingerprint: "FEDCBA9876543210FEDCBA9876543210FEDCBA98",
  expiresAt: "2026-06-01T00:00:00Z",
};

// An armored private key block that the mock imports: one with a body of length characters.
function armoredKey(body = "lQdGBGVa", length = body.length): string {
  return `-----BEGIN PGP PRIVATE KEY BLOCK-----\n\n${body.padEnd(length, "x")}\n-----END PGP PRIVATE KEY BLOCK-----\n`;
}

// The key as the API answers it: without its private key.
function responseOf(key: SigningKeyRecord) {
  const response: Partial<SigningKeyRecord> = { ...key };
  delete response.privateKey;
  return response;
}

function storeOf(keys: Array<SigningKeyRecord> = [releases, old], linked: Array<string> = []) {
  return createSigningKeysStore({
    keys,
    isLinked: (id) => linked.includes(id),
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

describe("createSigningKeysStore", () => {
  it("starts with the fixed keys", () => {
    const store = createSigningKeysStore({ actorId: () => actorId });

    expect(store.list({ offset: 0, limit: 100 }).data).toEqual(fixedSigningKeys.map(responseOf));
  });

  it("lists a page in the order of creation, with only the visible ones and the name", () => {
    const store = storeOf();

    expect(store.list(page).data).toEqual([responseOf(releases), responseOf(old)]);
    expect(store.list({ offset: 1, limit: 1 })).toEqual({
      data: [responseOf(old)],
      pagination: { offset: 1, limit: 1, nextOffset: null },
    });
    expect(store.list(page, (key) => key.id === old.id).data).toEqual([responseOf(old)]);
    expect(store.list(page, undefined, "old").data).toEqual([responseOf(old)]);
    expect(store.list(page, undefined, "ol").data).toEqual([]);
  });

  it("gets a key without its private key, and answers a missing one with signing-key-not-found", () => {
    const store = storeOf();

    const key = valueOf(store.get(releases.id));
    expect(key).toEqual(responseOf(releases));
    expect(key).not.toHaveProperty("privateKey");
    expect(problemOf(store.get(unknownId))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/signing-key-not-found",
    });
  });

  it("generates an RSA-4096 key as the actor, at now, with the user ID", () => {
    const store = storeOf();

    const generated = valueOf(
      store.generate({
        name: "nightly",
        userName: "Example Nightly",
        userEmail: "nightly@example.org",
        expiresAt: "2027-12-03T12:00:00.999+01:00",
      }),
    );

    expect(generated).toEqual({
      id: newId,
      name: "nightly",
      description: "",
      fingerprint: expect.stringMatching(/^[0-9A-F]{40}$/) as unknown,
      algorithm: "rsa4096",
      userIds: ["Example Nightly <nightly@example.org>"],
      expiresAt: "2027-12-03T11:00:00Z",
      origin: "generated",
      publicKey: placeholderArmor("PUBLIC", generated.fingerprint ?? ""),
      createdBy: actorId,
      updatedBy: actorId,
      createdAt: atSeconds,
      updatedAt: atSeconds,
    });
    expect(store.list(page).data.map(({ id }) => id)).toEqual([releases.id, old.id, newId]);
    expect(valueOf(store.exportKey(newId))).toBe(
      placeholderArmor("PRIVATE", generated.fingerprint ?? ""),
    );
  });

  it("generates a key without email that never expires", () => {
    const generated = valueOf(
      storeOf().generate({ name: "n", description: "D", userName: "N", userEmail: null }),
    );

    expect(generated).toMatchObject({ description: "D", userIds: ["N"], expiresAt: null });
  });

  it("checks a generation's members", () => {
    const store = storeOf();

    expect(problemOf(store.generate({}))).toMatchObject({
      status: 422,
      type: invalidBody,
      errors: [
        { pointer: "#/name", detail: "cannot be blank" },
        { pointer: "#/userName", detail: "cannot be blank" },
      ],
    });
    expect(
      problemOf(
        store.generate({
          name: "Bad Name",
          description: "\u0007",
          userName: "Me <me>",
          userEmail: "not an address",
          expiresAt: "2026-12-03T12:00:00Z",
        }),
      ).errors,
    ).toEqual([
      {
        pointer: "#/name",
        detail:
          "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
      },
      {
        pointer: "#/description",
        detail: "must not contain control characters other than tabs and line breaks",
      },
      { pointer: "#/userName", detail: "must not contain '<', '>', '(' or ')'" },
      { pointer: "#/userEmail", detail: "must be a valid email address" },
      { pointer: "#/expiresAt", detail: "must be in the future" },
    ]);
    expect(problemOf(store.generate({ name: "n", userName: "  " })).errors).toEqual([
      { pointer: "#/userName", detail: "cannot be blank" },
    ]);
    expect(problemOf(store.generate({ name: "n", userName: "a\tb" })).errors).toEqual([
      { pointer: "#/userName", detail: "must not contain control characters" },
    ]);
    expect(problemOf(store.generate({ name: "n", userName: "x".repeat(129) })).errors).toEqual([
      { pointer: "#/userName", detail: "the length must be between 1 and 128" },
    ]);
    expect(store.check({ name: "n" }, "generate")).toEqual(
      problemOf(store.generate({ name: "n" })),
    );
  });

  it("answers members that the API can't decode with 400", () => {
    const store = storeOf();

    expect(problemOf(store.generate({ name: "n", userName: "N", algorithm: "ed25519" }))).toEqual(
      badRequest,
    );
    expect(problemOf(store.generate({ name: 1, userName: "N" }))).toEqual(badRequest);
    expect(problemOf(store.generate({ name: "n", userName: "N", expiresAt: "tomorrow" }))).toEqual(
      badRequest,
    );
    expect(
      problemOf(store.importKey({ name: "n", privateKey: armoredKey(), userName: "N" })),
    ).toEqual(badRequest);
    expect(problemOf(store.patch(releases.id, { fingerprint: "X" }))).toEqual(badRequest);
  });

  it("answers a taken name with signing-key-name-taken", () => {
    const store = storeOf();

    expect(problemOf(store.generate({ name: "old", userName: "N" }))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/signing-key-name-taken",
    });
    expect(problemOf(store.patch(releases.id, { name: "old" }))).toMatchObject({ status: 409 });
    expect(valueOf(store.patch(releases.id, { name: "releases" })).name).toBe("releases");
  });

  it("imports an armored private key as it is, with fields derived from the text", () => {
    const store = storeOf();
    const text = armoredKey("lQdGBGVa", 3000);

    const imported = valueOf(
      store.importKey({ name: "legacy", description: "Old", privateKey: text, passphrase: "any" }),
    );

    expect(imported).toEqual({
      id: newId,
      name: "legacy",
      description: "Old",
      fingerprint: expect.stringMatching(/^[0-9A-F]{40}$/) as unknown,
      algorithm: "rsa2048",
      userIds: [`Imported key ${(imported.fingerprint ?? "").slice(-16)}`],
      expiresAt: null,
      origin: "imported",
      publicKey: placeholderArmor("PUBLIC", imported.fingerprint ?? ""),
      createdBy: actorId,
      updatedBy: actorId,
      createdAt: atSeconds,
      updatedAt: atSeconds,
    });
    expect(valueOf(store.exportKey(newId))).toBe(text);
  });

  it("derives an imported key's algorithm from the length of its text", () => {
    const algorithm = (length: number) =>
      valueOf(storeOf().importKey({ name: "k", privateKey: armoredKey("a", length) })).algorithm;

    expect(algorithm(600)).toBe("ed25519");
    expect(algorithm(3500)).toBe("rsa2048");
    expect(algorithm(6700)).toBe("rsa4096");
  });

  it("answers a repeated import with signing-key-exists", () => {
    const store = createSigningKeysStore({ keys: [], actorId: () => actorId });
    const text = armoredKey();

    valueOf(store.importKey({ name: "first", privateKey: text }));

    expect(problemOf(store.importKey({ name: "second", privateKey: text }))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/signing-key-exists",
    });
    expect(valueOf(store.importKey({ name: "other", privateKey: armoredKey("other") })).name).toBe(
      "other",
    );
  });

  it("answers a text that isn't one armored private key with invalid-signing-key", () => {
    const store = storeOf();
    const reason = (privateKey: string) =>
      problemOf(store.importKey({ name: "k", privateKey })).detail;

    expect(problemOf(store.importKey({ name: "k", privateKey: "key" }))).toMatchObject({
      status: 422,
      type: "https://pkgsilo/problems/invalid-signing-key",
      detail: "invalid OpenPGP key: malformed key: the text holds no armored OpenPGP block",
    });
    expect(reason(armoredKey() + armoredKey())).toBe(
      "invalid OpenPGP key: not exactly one key: the text holds 2 armored blocks",
    );
    expect(reason(placeholderArmor("PUBLIC", "F"))).toBe(
      "invalid OpenPGP key: no secret signing key: the text holds a public key; a private key is needed",
    );
    expect(reason("-----BEGIN PGP SIGNATURE-----\n\nx\n-----END PGP SIGNATURE-----")).toBe(
      'invalid OpenPGP key: malformed key: the text holds a "PGP SIGNATURE" block, not a private key',
    );
    expect(problemOf(store.importKey({ name: "k", privateKey: "" })).errors).toEqual([
      { pointer: "#/privateKey", detail: "cannot be blank" },
    ]);
  });

  it("patches the fields that it sets, and nothing without any", () => {
    const store = storeOf();

    expect(valueOf(store.patch(releases.id, {}))).toEqual(responseOf(releases));
    const patched = valueOf(store.patch(releases.id, { description: "New" }));
    expect(patched).toEqual({
      ...responseOf(releases),
      description: "New",
      updatedBy: actorId,
      updatedAt: atSeconds,
    });
    expect(valueOf(store.get(releases.id))).toEqual(patched);
    expect(problemOf(store.patch(releases.id, { name: null, description: null })).errors).toEqual([
      { pointer: "#/name", detail: "cannot be null" },
      { pointer: "#/description", detail: "cannot be null" },
    ]);
    expect(problemOf(store.patch(unknownId, { name: "x" }))).toMatchObject({ status: 404 });
  });

  it("changes the expiry to a future one or never, under the same fingerprint", () => {
    const store = storeOf();

    expect(valueOf(store.patch(old.id, { expiresAt: "2028-01-01T00:00:00Z" }))).toMatchObject({
      fingerprint: old.fingerprint,
      expiresAt: "2028-01-01T00:00:00Z",
    });
    expect(store.isExpired(old.id)).toBe(false);
    expect(valueOf(store.patch(old.id, { expiresAt: null })).expiresAt).toBeNull();
    expect(problemOf(store.patch(old.id, { expiresAt: "2026-12-03T12:00:00Z" }))).toMatchObject({
      status: 422,
      type: invalidBody,
      errors: [
        {
          pointer: "#/expiresAt",
          detail: "must be in the future, and within the 136 years that a key can last",
        },
      ],
    });
  });

  it("keeps the current expiry, even a past one", () => {
    const store = storeOf();

    expect(
      valueOf(store.replace(old.id, { name: "old", expiresAt: "2026-06-01T00:00:00.400Z" })),
    ).toMatchObject({ expiresAt: old.expiresAt, updatedAt: atSeconds });
    expect(store.isExpired(old.id)).toBe(true);
  });

  it("replaces every field, emptying the description and clearing the expiry left out", () => {
    const store = storeOf();

    expect(valueOf(store.replace(releases.id, { name: "renamed" }))).toMatchObject({
      name: "renamed",
      description: "",
      expiresAt: null,
    });
    expect(problemOf(store.replace(releases.id, {})).errors).toEqual([
      { pointer: "#/name", detail: "cannot be blank" },
    ]);
    expect(problemOf(store.replace(unknownId, { name: "x" }))).toMatchObject({ status: 404 });
  });

  it("deletes a key, unless a repository links it", () => {
    const store = storeOf([releases, old], [releases.id]);

    expect(problemOf(store.remove(releases.id))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/signing-key-in-use",
    });
    expect(valueOf(store.remove(old.id))).toBeUndefined();
    expect(problemOf(store.get(old.id))).toMatchObject({ status: 404 });
    expect(problemOf(store.remove(old.id))).toMatchObject({ status: 404 });
    expect(problemOf(store.exportKey(old.id))).toMatchObject({ status: 404 });
  });

  it("tells which keys expired", () => {
    const store = storeOf();

    expect(store.isExpired(releases.id)).toBe(false);
    expect(store.isExpired(old.id)).toBe(true);
    expect(store.isExpired(unknownId)).toBe(false);
  });
});
