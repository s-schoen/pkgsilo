import { describe, expect, it } from "vitest";

import {
  createPolicySchema,
  policyNameSchema,
  policySourceMaxBytes,
  policySourceSchema,
} from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

// The first message for value, or undefined for a valid one.
function errorOf(value: string) {
  return policyNameSchema.safeParse(value).error?.issues[0]?.message;
}

// The first message of the source's schema for value, or undefined for a valid one.
function sourceErrorOf(value: string) {
  return policySourceSchema.safeParse(value).error?.issues[0]?.message;
}

describe("policyNameSchema", () => {
  it.each(["admins", "A", "Admins may do everything", "😀".repeat(128)])("accepts %s", (value) => {
    expect(errorOf(value)).toBeUndefined();
  });

  it.each(["", "   "])("requires a name, not %j", (value) => {
    expect(errorOf(value)).toBe(m.policyNameRequired());
  });

  it.each(["admins\neverything", "admins\teverything", "a".repeat(129)])("rejects %j", (value) => {
    expect(errorOf(value)).toBe(m.policyNameInvalid());
  });
});

describe("policySourceSchema", () => {
  it.each([
    "permit (principal, action, resource);",
    "a".repeat(policySourceMaxBytes),
    // 4 bytes each in UTF-8: exactly the limit.
    "😀".repeat(policySourceMaxBytes / 4),
  ])("accepts a source of %#", (value) => {
    expect(sourceErrorOf(value)).toBeUndefined();
  });

  it.each(["", "  \n\t "])("requires a source, not %j", (value) => {
    expect(sourceErrorOf(value)).toBe(m.policySourceRequired());
  });

  // The limit counts bytes, not characters: 4097 emojis are 4097 characters but 16388 bytes.
  it.each(["a".repeat(policySourceMaxBytes + 1), "😀".repeat(policySourceMaxBytes / 4 + 1)])(
    "rejects a source over 16 KiB (%#)",
    (value) => {
      expect(sourceErrorOf(value)).toBe(m.policySourceTooLong());
    },
  );
});

describe("createPolicySchema", () => {
  it("accepts a valid name and source", () => {
    expect(
      createPolicySchema.safeParse({
        name: "readers",
        source: "permit (principal, action, resource);",
      }).success,
    ).toBe(true);
  });

  it("checks the rules of both fields", () => {
    const issues = createPolicySchema.safeParse({ name: " ", source: "" }).error?.issues;
    expect(issues?.map(({ path, message }) => [path, message])).toEqual([
      [["name"], m.policyNameRequired()],
      [["source"], m.policySourceRequired()],
    ]);
  });
});
