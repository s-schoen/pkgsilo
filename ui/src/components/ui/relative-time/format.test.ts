import { describe, expect, it } from "vitest";

import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time/format.ts";

const now = new Date("2026-11-22T12:00:00Z");

function ago(seconds: number) {
  return new Date(now.getTime() - seconds * 1000);
}

describe("formatRelativeTime", () => {
  it.each([
    [0, "now"],
    [59, "now"],
    [60, "1 minute ago"],
    [3 * 60 * 60, "3 hours ago"],
    [24 * 60 * 60, "yesterday"],
    [3 * 24 * 60 * 60, "3 days ago"],
    [8 * 24 * 60 * 60, "1 week ago"],
    [40 * 24 * 60 * 60, "1 month ago"],
    [800 * 24 * 60 * 60, "2 years ago"],
    [-2 * 60 * 60, "in 2 hours"],
    [-3 * 24 * 60 * 60, "in 3 days"],
    // The expiry of a key that was just created for 30, 90 or 365 days.
    [-30 * 24 * 60 * 60 + 5, "in 1 month"],
    [-90 * 24 * 60 * 60 + 5, "in 3 months"],
    [-365 * 24 * 60 * 60 + 5, "in 1 year"],
  ])("of %i seconds ago is %s", (seconds, want) => {
    expect(formatRelativeTime(ago(seconds), "en", now)).toBe(want);
  });

  it("follows the locale", () => {
    expect(formatRelativeTime(ago(3 * 24 * 60 * 60), "de", now)).toBe("vor 3 Tagen");
  });

  // In the local time zone, as the calendar's days are.
  it.each([
    ["the day after tomorrow, less than 48 hours away", new Date(2026, 11, 24, 11), "in 2 days"],
    ["tomorrow", new Date(2026, 11, 23, 23), "tomorrow"],
    ["this night, hours away", new Date(2026, 11, 23, 1), "in 13 hours"],
    ["the day before yesterday, less than 48 hours ago", new Date(2026, 11, 20, 13), "2 days ago"],
    ["two calendar months ago", new Date(2026, 9, 25, 12), "2 months ago"],
    ["the December after next", new Date(2028, 11, 1, 12), "in 2 years"],
    ["next year, days away", new Date(2027, 0, 2, 12), "in 2 weeks"],
  ])("names %s for what it is", (_name, date, want) => {
    expect(formatRelativeTime(date, "en", new Date(2026, 11, 22, 12))).toBe(want);
  });

  it("names the days that German has a word for by the calendar", () => {
    const noon = new Date(2026, 11, 22, 12);
    expect(formatRelativeTime(new Date(2026, 11, 24, 11), "de", noon)).toBe("übermorgen");
    expect(formatRelativeTime(new Date(2026, 11, 20, 13), "de", noon)).toBe("vorgestern");
  });
});

describe("formatDateTime", () => {
  it("writes the date and the time in the locale", () => {
    const date = new Date(2026, 10, 22, 15, 4);
    expect(formatDateTime(date, "en")).toBe("Nov 22, 2026, 3:04 PM");
    expect(formatDateTime(date, "de")).toBe("22.11.2026, 15:04");
  });
});
