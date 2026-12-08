import { describe, expect, it } from "vitest";

import {
  algorithmLabel,
  groupedFingerprint,
  isExpired,
  shortFingerprint,
} from "@/features/signing-keys/utils/signing-key-format.ts";

const fingerprint = "0123456789ABCDEF0123456789ABCDEF01234567";

describe("algorithmLabel", () => {
  it.each([
    ["rsa4096", "RSA-4096"],
    ["rsa2048", "RSA-2048"],
    ["ed25519", "Ed25519"],
    ["ed448", "ed448"],
  ])("names %s %s", (algorithm, label) => {
    expect(algorithmLabel(algorithm)).toBe(label);
  });
});

describe("shortFingerprint", () => {
  it("keeps the last 16 hex digits", () => {
    expect(shortFingerprint(fingerprint)).toBe("…89ABCDEF01234567");
  });

  it("keeps a short one as it is", () => {
    expect(shortFingerprint("89ABCDEF01234567")).toBe("89ABCDEF01234567");
  });
});

describe("groupedFingerprint", () => {
  it("groups the hex digits by four", () => {
    expect(groupedFingerprint(fingerprint)).toBe(
      "0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567",
    );
  });
});

describe("isExpired", () => {
  const now = Date.parse("2026-12-08T12:00:00Z");

  it("never expires without an expiry", () => {
    expect(isExpired(null, now)).toBe(false);
  });

  it("has expired at and after its expiry", () => {
    expect(isExpired("2026-12-08T12:00:00Z", now)).toBe(true);
    expect(isExpired("2026-06-30T00:00:00Z", now)).toBe(true);
  });

  it("hasn't expired before its expiry", () => {
    expect(isExpired("2099-01-01T00:00:00Z", now)).toBe(false);
  });
});
