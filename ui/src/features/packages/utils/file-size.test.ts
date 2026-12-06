import { describe, expect, it } from "vitest";

import { formatFileSize } from "@/features/packages/utils/file-size.ts";

describe("formatFileSize", () => {
  it.each([
    [0, "0 byte"],
    [87, "87 byte"],
    [999, "999 byte"],
    [1000, "1 kB"],
    [1536, "1.5 kB"],
    [2_345_678, "2.3 MB"],
    [1_073_741_824, "1.1 GB"],
    [5e15, "5,000 TB"],
  ])("formats %d bytes as %s", (bytes, expected) => {
    expect(formatFileSize(bytes, "en")).toBe(expected);
  });

  it("follows the locale", () => {
    expect(formatFileSize(1536, "de")).toBe("1,5 kB");
  });
});
