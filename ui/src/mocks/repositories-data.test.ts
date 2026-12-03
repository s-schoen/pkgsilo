import { describe, expect, it } from "vitest";

import { fixedIdentities } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";

describe("fixedRepositories", () => {
  it("holds uniquely named repositories of both formats that refer to fixed identities", () => {
    const identityIds = fixedIdentities.map(({ id }) => id);
    const ids = new Set(fixedRepositories.map(({ id }) => id));
    const names = new Set(fixedRepositories.map(({ name }) => name));

    expect(ids.size).toBe(fixedRepositories.length);
    expect(names.size).toBe(fixedRepositories.length);
    expect(new Set(fixedRepositories.map(({ format }) => format))).toEqual(new Set(["deb", "rpm"]));
    for (const { createdBy, updatedBy } of fixedRepositories) {
      expect(identityIds).toContain(createdBy);
      expect(identityIds).toContain(updatedBy);
    }
  });

  it("has a description over several lines and one without a description", () => {
    const descriptions = fixedRepositories.map(({ description }) => description ?? "");

    expect(descriptions.some((description) => description.includes("\n"))).toBe(true);
    expect(descriptions).toContain("");
  });

  it("is in the order of the API's list: by creation, then by id", () => {
    const ordered = fixedRepositories.toSorted(
      (a, b) => (a.createdAt ?? "").localeCompare(b.createdAt ?? "") || a.id.localeCompare(b.id),
    );

    expect(fixedRepositories).toEqual(ordered);
  });
});
