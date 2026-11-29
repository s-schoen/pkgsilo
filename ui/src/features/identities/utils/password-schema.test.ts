import { describe, expect, it } from "vitest";

import { passwordFormSchema } from "@/features/identities/utils/password-schema.ts";
import { m } from "@/paraglide/messages.js";

import type {
  PasswordFormValues,
  PasswordMode,
} from "@/features/identities/utils/password-schema.ts";

// The messages of the issues of values, by field.
function errorsOf(mode: PasswordMode, values: PasswordFormValues) {
  const issues = passwordFormSchema(mode).safeParse(values).error?.issues ?? [];
  return Object.fromEntries(issues.map((issue) => [issue.path.join("."), issue.message]));
}

describe("passwordFormSchema", () => {
  it("accepts any new password that's confirmed, without a current one to reset", () => {
    expect(
      errorsOf("reset", { currentPassword: "", newPassword: " ", confirmPassword: " " }),
    ).toEqual({});
  });

  it("needs the current password to change one", () => {
    expect(
      errorsOf("change", { currentPassword: "", newPassword: "b", confirmPassword: "b" }),
    ).toEqual({ currentPassword: m.passwordCurrentRequired() });
    expect(
      errorsOf("change", { currentPassword: "a", newPassword: "b", confirmPassword: "b" }),
    ).toEqual({});
  });

  it("needs a new password", () => {
    expect(
      errorsOf("reset", { currentPassword: "", newPassword: "", confirmPassword: "" }),
    ).toEqual({ newPassword: m.passwordNewRequired() });
  });

  it("needs the confirmation to match", () => {
    expect(
      errorsOf("reset", { currentPassword: "", newPassword: "b", confirmPassword: "c" }),
    ).toEqual({ confirmPassword: m.passwordMismatch() });
  });
});
