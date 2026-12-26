import { describe, expect, it } from "vitest";

import { fixedIdentities } from "@/mocks/identities-data.ts";
import { fixedDistributions, fixedRepositories } from "@/mocks/repositories-data.ts";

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

describe("fixedDistributions", () => {
  it("belong to fixed repositories, each name once within its repository, by fixed identities", () => {
    const identityIds = fixedIdentities.map(({ id }) => id);
    const repositoryIds = fixedRepositories.map(({ id }) => id);
    const keys = new Set(
      fixedDistributions.map(({ repositoryId, name }) => `${repositoryId}/${name}`),
    );

    expect(keys.size).toBe(fixedDistributions.length);
    for (const { repositoryId, createdBy, updatedBy } of fixedDistributions) {
      expect(repositoryIds).toContain(repositoryId);
      expect(identityIds).toContain(createdBy);
      expect(identityIds).toContain(updatedBy);
    }
    // A repository without distributions shows the tab's empty state.
    expect(
      fixedRepositories.some(({ id }) => !fixedDistributions.some((d) => d.repositoryId === id)),
    ).toBe(true);
  });

  it("is in the order of the API's lists: by repository, then by creation and name", () => {
    const ordered = fixedDistributions.toSorted(
      (a, b) =>
        repositoryIndex(a.repositoryId) - repositoryIndex(b.repositoryId) ||
        a.createdAt.localeCompare(b.createdAt) ||
        a.name.localeCompare(b.name),
    );

    expect(fixedDistributions).toEqual(ordered);
  });
});

function repositoryIndex(id: string): number {
  return fixedRepositories.findIndex((repository) => repository.id === id);
}
