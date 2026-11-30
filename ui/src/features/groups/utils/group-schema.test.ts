import { describe, expect, it } from "vitest";

import { createGroupSchema, groupNameSchema } from "@/features/groups/utils/group-schema.ts";
import { m } from "@/paraglide/messages.js";

// The first message for value, or undefined for a valid one.
function errorOf(value: string) {
  return groupNameSchema.safeParse(value).error?.issues[0]?.message;
}

describe("groupNameSchema", () => {
  it.each(["builders", "A", "Release builders", "😀".repeat(128)])("accepts %s", (value) => {
    expect(errorOf(value)).toBeUndefined();
  });

  it.each(["", "   "])("requires a name, not %j", (value) => {
    expect(errorOf(value)).toBe(m.groupNameRequired());
  });

  it.each(["release\nbuilders", "release\tbuilders", "a".repeat(129)])("rejects %j", (value) => {
    expect(errorOf(value)).toBe(m.groupNameInvalid());
  });
});

describe("createGroupSchema", () => {
  it("accepts a valid name", () => {
    expect(createGroupSchema.safeParse({ name: "builders" }).success).toBe(true);
  });

  it("checks the name's rules", () => {
    expect(createGroupSchema.safeParse({ name: " " }).error?.issues[0]?.message).toBe(
      m.groupNameRequired(),
    );
  });
});
