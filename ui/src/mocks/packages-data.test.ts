import { describe, expect, it } from "vitest";

import { fixedIdentities } from "@/mocks/identities-data.ts";
import { compareVersions, filenameOf, fixedPackages } from "@/mocks/packages-data.ts";
import { fixedDistributions, fixedRepositories } from "@/mocks/repositories-data.ts";

describe("fixedPackages", () => {
  it("belong to fixed repositories, published only into their distributions, by fixed identities", () => {
    const identityIds = fixedIdentities.map(({ id }) => id);

    for (const pkg of fixedPackages) {
      const repository = fixedRepositories.find(({ id }) => id === pkg.repositoryId);
      const names = fixedDistributions
        .filter(({ repositoryId }) => repositoryId === pkg.repositoryId)
        .map(({ name }) => name);

      expect(repository).toBeDefined();
      expect(identityIds).toContain(pkg.createdBy);
      expect(names).toEqual(expect.arrayContaining(pkg.distributions));
      expect(pkg.distributions).toEqual(pkg.distributions.toSorted());
    }
  });

  it("has unique ids and SHA-256s, and each name, version and architecture once per repository", () => {
    const identities = fixedPackages.map(
      ({ repositoryId, name, version, architecture }) =>
        `${repositoryId} ${name} ${version} ${architecture}`,
    );

    expect(new Set(fixedPackages.map(({ id }) => id)).size).toBe(fixedPackages.length);
    expect(new Set(fixedPackages.map(({ sha256 }) => sha256)).size).toBe(fixedPackages.length);
    expect(new Set(identities).size).toBe(fixedPackages.length);
    for (const { sha256 } of fixedPackages) {
      expect(sha256).toMatch(/^[0-9a-f]{64}$/);
    }
  });

  it("covers several versions of a name, all and noarch, and packages in no distribution", () => {
    const hellos = fixedPackages.filter(({ name }) => name === "hello");
    const repositoryIds = new Set(fixedPackages.map(({ repositoryId }) => repositoryId));

    expect(new Set(hellos.map(({ version }) => version)).size).toBeGreaterThan(2);
    expect(new Set(hellos.map(({ architecture }) => architecture)).size).toBeGreaterThan(1);
    expect(fixedPackages.map(({ architecture }) => architecture)).toEqual(
      expect.arrayContaining(["all", "noarch"]),
    );
    expect(fixedPackages.some(({ distributions }) => distributions.length === 0)).toBe(true);
    expect(fixedPackages.some(({ distributions }) => distributions.length > 1)).toBe(true);
    expect(fixedRepositories.some(({ id }) => !repositoryIds.has(id))).toBe(true);
  });
});

describe("filenameOf", () => {
  it("derives the name of a deb's and an rpm's file without the epoch", () => {
    expect(filenameOf("deb", "hello", "1:2.10-3", "amd64")).toBe("hello_2.10-3_amd64.deb");
    expect(filenameOf("rpm", "hello", "1:2.10-3.el9", "x86_64")).toBe(
      "hello-2.10-3.el9.x86_64.rpm",
    );
  });
});

describe("compareVersions", () => {
  it.each([
    ["2.10-3", "2.9-1"],
    ["2.12~rc1-1", "2.10-3"],
    ["2.12-1", "2.12~rc1-1"],
    ["1.0", "1.0~rc1"],
    ["1:1.0", "2.0"],
    ["1.0a", "1.0"],
    ["1.0-1.el9", "1.0-1"],
  ])("orders %s after %s", (newer, older) => {
    expect(compareVersions(newer, older)).toBe(1);
    expect(compareVersions(older, newer)).toBe(-1);
  });

  it("finds equal versions equal, an epoch of 0 too", () => {
    expect(compareVersions("2.10-3", "2.10-3")).toBe(0);
    expect(compareVersions("0:2.10-3", "2.10-3")).toBe(0);
  });
});
