import { describe, expect, it } from "vitest";

import { packageOverviewOf } from "@/mocks/package-overview.ts";
import { fixedPackages } from "@/mocks/packages-data.ts";

import type { PackageRecord } from "@/mocks/packages-data.ts";

const repositoryId = "00000000-0000-4000-8000-000000000001";
const emptyId = "00000000-0000-4000-8000-000000000002";
const unreadableId = "00000000-0000-4000-8000-000000000003";
const now = new Date("2026-12-22T12:00:00Z");

// A package of the repository, uploaded at createdAt.
function pkg(id: string, createdAt: string, overrides: Partial<PackageRecord> = {}) {
  return { ...fixedPackages[0], id, repositoryId, size: 10, createdAt, ...overrides };
}

describe("packageOverviewOf", () => {
  it("counts the packages of the readable repositories, those without packages included", () => {
    const { repositories, latest } = packageOverviewOf(
      [repositoryId, emptyId],
      [
        pkg("a", "2026-12-01T00:00:00Z"),
        pkg("b", "2026-12-02T00:00:00Z", { distributions: [] }),
        pkg("c", "2026-12-03T00:00:00Z", { repositoryId: unreadableId }),
      ],
      now,
    );

    expect(repositories).toEqual([
      { repositoryId, packages: 2, size: 20, unpublished: 1 },
      { repositoryId: emptyId, packages: 0, size: 0, unpublished: 0 },
    ]);
    expect(latest?.map(({ id }) => id)).toEqual(["b", "a"]);
  });

  it("counts the uploads by UTC day, from the first day of the month 11 months ago", () => {
    const { uploads } = packageOverviewOf(
      [repositoryId],
      [
        pkg("a", "2026-12-22T00:30:00+02:00"),
        pkg("b", "2026-12-21T01:00:00Z"),
        pkg("c", "2026-01-01T00:00:00Z"),
        pkg("d", "2025-12-31T23:59:59Z"),
        pkg("e", "2026-12-23T00:00:00Z"),
      ],
      now,
    );

    expect(uploads).toEqual([
      { date: "2026-01-01", packages: 1 },
      { date: "2026-12-21", packages: 2 },
    ]);
  });

  it("lists the 10 newest packages, those of the same time by id", () => {
    const packages = Array.from({ length: 12 }, (_, index) =>
      pkg(String.fromCodePoint(108 - index), "2026-12-01T00:00:00Z"),
    );
    const { latest } = packageOverviewOf([repositoryId], packages, now);

    expect(latest?.map(({ id }) => id).join("")).toBe("abcdefghij");
  });
});
