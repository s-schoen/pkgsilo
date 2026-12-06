import { describe, expect, it } from "vitest";

import { homepageHref, packageFileHref } from "@/features/packages/utils/package-links.ts";

describe("packageFileHref", () => {
  it("is the package's file in the API", () => {
    expect(packageFileHref("r1", "p1")).toBe("/api/v1/repositories/r1/packages/p1/file");
  });
});

describe("homepageHref", () => {
  it.each(["https://example.org/hello", "http://example.org/"])("links %s", (homepage) => {
    expect(homepageHref(homepage)).toBe(homepage);
  });

  it.each([
    "javascript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "ftp://example.org/",
    "example.org",
    "",
  ])("doesn't link %s", (homepage) => {
    expect(homepageHref(homepage)).toBeUndefined();
  });
});
