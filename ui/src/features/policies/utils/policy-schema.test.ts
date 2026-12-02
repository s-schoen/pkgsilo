import { describe, expect, it } from "vitest";

import { policyNameSchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

// The first message for value, or undefined for a valid one.
function errorOf(value: string) {
  return policyNameSchema.safeParse(value).error?.issues[0]?.message;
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
