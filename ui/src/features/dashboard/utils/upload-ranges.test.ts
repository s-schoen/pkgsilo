import { describe, expect, it } from "vitest";

import { uploadsByDay, uploadsByMonth, utcDay } from "@/features/dashboard/utils/upload-ranges.ts";

import type { UploadCount } from "@/features/dashboard/utils/upload-ranges.ts";

// The counts as [day, packages], for the comparison.
function entries(counts: Array<UploadCount>) {
  return counts.map(({ start, packages }) => [start.toISOString(), packages]);
}

describe("utcDay", () => {
  it.each([
    ["2026-12-22T23:59:59.999Z", "2026-12-22"],
    ["2026-12-23T00:00:00Z", "2026-12-23"],
    // Shortly after midnight in Germany, it's still the day before in UTC.
    ["2026-12-23T00:30:00+01:00", "2026-12-22"],
    ["2027-01-01T00:30:00+01:00", "2026-12-31"],
  ])("takes the UTC day of %s", (time, expected) => {
    expect(utcDay(new Date(time))).toBe(expected);
  });
});

describe("uploadsByDay", () => {
  it("lists 30 days until today, with 0 for those without uploads", () => {
    const counts = uploadsByDay(
      [
        { date: "2026-11-22", packages: 9 },
        { date: "2026-11-23", packages: 2 },
        { date: "2026-12-22", packages: 5 },
      ],
      "2026-12-22",
    );

    expect(counts).toHaveLength(30);
    expect(entries(counts)[0]).toEqual(["2026-11-23T00:00:00.000Z", 2]);
    expect(entries(counts)[1]).toEqual(["2026-11-24T00:00:00.000Z", 0]);
    expect(entries(counts).at(-1)).toEqual(["2026-12-22T00:00:00.000Z", 5]);
    // The day before the range doesn't count.
    expect(counts.reduce((sum, { packages }) => sum + packages, 0)).toBe(7);
  });

  it("crosses the end of a year", () => {
    const counts = uploadsByDay([{ date: "2026-12-31", packages: 3 }], "2027-01-01");

    expect(entries(counts).slice(-2)).toEqual([
      ["2026-12-31T00:00:00.000Z", 3],
      ["2027-01-01T00:00:00.000Z", 0],
    ]);
    expect(entries(counts)[0]).toEqual(["2026-12-03T00:00:00.000Z", 0]);
  });

  it("crosses the end of February in a leap year", () => {
    expect(entries(uploadsByDay([], "2028-03-01")).slice(-2)).toEqual([
      ["2028-02-29T00:00:00.000Z", 0],
      ["2028-03-01T00:00:00.000Z", 0],
    ]);
  });
});

describe("uploadsByMonth", () => {
  it("sums the days of 12 months, across the end of a year", () => {
    const counts = uploadsByMonth(
      [
        { date: "2026-02-01", packages: 1 },
        { date: "2026-02-28", packages: 2 },
        { date: "2026-12-31", packages: 4 },
        { date: "2027-01-01", packages: 8 },
      ],
      "2027-01-15",
    );

    expect(counts).toHaveLength(12);
    expect(entries(counts)[0]).toEqual(["2026-02-01T00:00:00.000Z", 3]);
    expect(entries(counts)[1]).toEqual(["2026-03-01T00:00:00.000Z", 0]);
    expect(entries(counts).slice(-2)).toEqual([
      ["2026-12-01T00:00:00.000Z", 4],
      ["2027-01-01T00:00:00.000Z", 8],
    ]);
  });

  it("lists each month once on the last day of a long month", () => {
    const months = uploadsByMonth([], "2026-12-31").map(({ start }) => utcDay(start).slice(0, 7));

    expect(months).toEqual([
      "2026-01",
      "2026-02",
      "2026-03",
      "2026-04",
      "2026-05",
      "2026-06",
      "2026-07",
      "2026-08",
      "2026-09",
      "2026-10",
      "2026-11",
      "2026-12",
    ]);
  });

  it("leaves out the same month of the year before", () => {
    const counts = uploadsByMonth([{ date: "2025-12-31", packages: 1 }], "2026-12-01");
    expect(counts.every(({ packages }) => packages === 0)).toBe(true);
  });
});
