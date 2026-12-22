import { describe, expect, it } from "vitest";

import { fixedIdentities } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";

// The day of the mock's fixed data: the expired key has expired by then, the others haven't.
const today = new Date("2026-12-08T00:00:00Z");

describe("fixedSigningKeys", () => {
  it("holds uniquely named keys with unique fingerprints by fixed identities", () => {
    const identityIds = fixedIdentities.map(({ id }) => id);

    expect(new Set(fixedSigningKeys.map(({ id }) => id)).size).toBe(fixedSigningKeys.length);
    expect(new Set(fixedSigningKeys.map(({ name }) => name)).size).toBe(fixedSigningKeys.length);
    expect(new Set(fixedSigningKeys.map(({ fingerprint }) => fingerprint)).size).toBe(
      fixedSigningKeys.length,
    );
    for (const { fingerprint, createdBy, updatedBy } of fixedSigningKeys) {
      expect(fingerprint).toMatch(/^[0-9A-F]{40}$/);
      expect(identityIds).toContain(createdBy);
      expect(identityIds).toContain(updatedBy);
    }
  });

  it("has a generated key, an imported RSA-2048 key, and an expired key", () => {
    expect(fixedSigningKeys.some(({ origin }) => origin === "generated")).toBe(true);
    expect(
      fixedSigningKeys.some(
        ({ origin, algorithm }) => origin === "imported" && algorithm === "rsa2048",
      ),
    ).toBe(true);
    expect(
      fixedSigningKeys.some(({ expiresAt }) => expiresAt !== null && new Date(expiresAt) < today),
    ).toBe(true);
  });

  it("is linked by repositories: one key without expiry, one expired and one that expires soon", () => {
    const linked = fixedRepositories.flatMap(({ signingKeyId }) =>
      signingKeyId == null ? [] : [signingKeyId],
    );

    const keys = fixedSigningKeys.filter(({ id }) => linked.includes(id));
    const inThirtyDays = new Date(Date.now() + 30 * 24 * 60 * 60 * 1000);

    expect(keys).toHaveLength(new Set(linked).size);
    expect(keys.some(({ expiresAt }) => expiresAt === null)).toBe(true);
    expect(keys.some(({ expiresAt }) => expiresAt !== null && new Date(expiresAt) < today)).toBe(
      true,
    );
    expect(
      keys.some(
        ({ expiresAt }) =>
          expiresAt !== null &&
          new Date(expiresAt) > new Date() &&
          new Date(expiresAt) < inThirtyDays,
      ),
    ).toBe(true);
  });

  it("is in the order of the API's list: by creation, then by id", () => {
    const ordered = fixedSigningKeys.toSorted(
      (a, b) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id),
    );

    expect(fixedSigningKeys).toEqual(ordered);
  });
});
