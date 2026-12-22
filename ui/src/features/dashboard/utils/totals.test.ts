import { describe, expect, it } from "vitest";

import { packageTotals, repositoryFormats } from "@/features/dashboard/utils/totals.ts";

const id = "00000000-0000-4000-8000-000000000401";

describe("repositoryFormats", () => {
  it("counts the repositories by format", () => {
    expect(
      repositoryFormats([
        { id, format: "rpm" },
        { id, format: "deb" },
        { id, format: "rpm" },
      ]),
    ).toEqual([
      { format: "deb", count: 1 },
      { format: "rpm", count: 2 },
    ]);
  });

  it("leaves out hidden formats and those that no repository has", () => {
    expect(repositoryFormats([{ id, format: "deb" }, { id }])).toEqual([
      { format: "deb", count: 1 },
    ]);
    expect(repositoryFormats([{ id }])).toEqual([]);
  });
});

describe("packageTotals", () => {
  it("sums the packages and the sizes that aren't hidden", () => {
    expect(
      packageTotals([
        { repositoryId: id, packages: 2, size: 300 },
        { repositoryId: id, packages: 3 },
        { repositoryId: id, packages: 1, size: 50 },
      ]),
    ).toEqual({ packages: 6, size: 350 });
  });

  it("has the size 0 without packages", () => {
    expect(packageTotals([])).toEqual({ packages: 0, size: 0 });
    expect(packageTotals([{ repositoryId: id, packages: 0, size: 0 }])).toEqual({
      packages: 0,
      size: 0,
    });
  });

  it("has no size if every package's is hidden, even next to an empty repository", () => {
    expect(
      packageTotals([
        { repositoryId: id, packages: 3 },
        { repositoryId: id, packages: 0, size: 0 },
      ]),
    ).toEqual({ packages: 3, size: undefined });
  });
});
