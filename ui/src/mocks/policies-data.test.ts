import { describe, expect, it } from "vitest";

import { fixedGroups } from "@/mocks/groups-data.ts";
import { fixedIdentities, pkgsiloId } from "@/mocks/identities-data.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";

describe("fixedPolicies", () => {
  it("holds uniquely named policies that refer to fixed identities or to pkgsilo", () => {
    const identityIds = [...fixedIdentities.map(({ id }) => id), pkgsiloId];
    const ids = new Set(fixedPolicies.map(({ id }) => id));
    const names = new Set(fixedPolicies.map(({ name }) => name));

    expect(ids.size).toBe(fixedPolicies.length);
    expect(names.size).toBe(fixedPolicies.length);
    for (const { createdBy, updatedBy } of fixedPolicies) {
      expect(identityIds).toContain(createdBy);
      expect(identityIds).toContain(updatedBy);
    }
    expect(fixedPolicies.some(({ createdBy }) => createdBy === pkgsiloId)).toBe(true);
  });

  it("is in the order of the API's list: by creation, then by id", () => {
    const ordered = fixedPolicies.toSorted(
      (a, b) => (a.createdAt ?? "").localeCompare(b.createdAt ?? "") || a.id.localeCompare(b.id),
    );

    expect(fixedPolicies).toEqual(ordered);
  });

  it("has sources with a permit and a forbid, which name only fixed objects", () => {
    const fixed: Record<string, ReadonlyArray<{ id: string }>> = {
      Group: fixedGroups,
      Identity: fixedIdentities,
      Repository: fixedRepositories,
      SigningKey: fixedSigningKeys,
    };
    const sources = fixedPolicies.map(({ source }) => source ?? "");

    expect(sources.some((source) => source.includes("permit ("))).toBe(true);
    expect(sources.some((source) => source.includes("forbid ("))).toBe(true);
    for (const source of sources) {
      for (const [, type = "", id] of source.matchAll(/\b(?!Action)(\w+)::"([^"]+)"/g)) {
        expect(fixed[type]?.map((object) => object.id)).toContain(id);
      }
    }
  });
});
