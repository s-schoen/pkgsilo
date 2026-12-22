import { describe, expect, it } from "vitest";

import { rankRepositories } from "@/features/dashboard/utils/repository-ranking.ts";

// Repositories r1, r2, … with these numbers of packages.
function withPackages(...counts: Array<number>) {
  return {
    overview: counts.map((packages, index) => ({ repositoryId: `id-${index + 1}`, packages })),
    repositories: counts.map((_, index) => ({ id: `id-${index + 1}`, name: `r${index + 1}` })),
  };
}

describe("rankRepositories", () => {
  it("names all of 10 repositories, largest first", () => {
    const { overview, repositories } = withPackages(1, 2, 3, 4, 5, 6, 7, 8, 9, 10);
    const { largest, other } = rankRepositories(overview, repositories, "packages");

    expect(largest.map(({ value }) => value)).toEqual([10, 9, 8, 7, 6, 5, 4, 3, 2, 1]);
    expect(largest[0]).toEqual({ id: "id-10", name: "r10", value: 10 });
    expect(other).toBeUndefined();
  });

  it("sums the rest of more than 10 repositories", () => {
    const eleven = withPackages(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11);
    const ranking = rankRepositories(eleven.overview, eleven.repositories, "packages");
    expect(ranking.largest.map(({ value }) => value)).toEqual([11, 10, 9, 8, 7, 6, 5, 4, 3, 2]);
    expect(ranking.other).toBe(1);

    const twelve = withPackages(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12);
    expect(rankRepositories(twelve.overview, twelve.repositories, "packages").other).toBe(3);
  });

  it("orders repositories of the same value by name", () => {
    const { overview } = withPackages(5, 5, 7, 5);
    const repositories = ["c", "a", "z", "b"].map((name, index) => ({
      id: `id-${index + 1}`,
      name,
    }));

    const { largest } = rankRepositories(overview, repositories, "packages");
    expect(largest.map(({ name }) => name)).toEqual(["z", "a", "b", "c"]);
  });

  it("ranks by size without the hidden ones", () => {
    const { repositories } = withPackages(1, 1, 1);
    const overview = [
      { repositoryId: "id-1", packages: 9, size: 100 },
      { repositoryId: "id-2", packages: 1, size: 300 },
      { repositoryId: "id-3", packages: 5 },
    ];

    const { largest } = rankRepositories(overview, repositories, "size");
    expect(largest.map(({ name }) => name)).toEqual(["r2", "r1"]);
  });

  it("leaves out repositories without packages", () => {
    const { overview, repositories } = withPackages(0, 0);
    expect(rankRepositories(overview, repositories, "packages")).toEqual({
      largest: [],
      other: undefined,
    });
  });

  it("takes the id for a hidden name", () => {
    const { overview } = withPackages(1);
    const { largest } = rankRepositories(overview, [{ id: "id-1" }], "packages");
    expect(largest).toEqual([{ id: "id-1", name: "id-1", value: 1 }]);
  });
});
