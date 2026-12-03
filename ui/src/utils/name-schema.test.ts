import { describe, expect, it } from "vitest";
import { z } from "zod/v4";

import { nameSchema } from "@/utils/name-schema.ts";

const schema = nameSchema(z.string(), { required: () => "required", invalid: () => "invalid" });

// The first message for value, or undefined for a valid one.
function errorOf(value: string) {
  return schema.safeParse(value).error?.issues[0]?.message;
}

describe("nameSchema", () => {
  it.each(["builders", "A", "Release builders", "😀".repeat(128)])("accepts %s", (value) => {
    expect(errorOf(value)).toBeUndefined();
  });

  it.each(["", "   "])("requires a name, not %j", (value) => {
    expect(errorOf(value)).toBe("required");
  });

  it.each(["release\nbuilders", "release\tbuilders", "a".repeat(129)])("rejects %j", (value) => {
    expect(errorOf(value)).toBe("invalid");
  });
});
