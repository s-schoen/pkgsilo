import { z } from "zod/v4";

import { SetPasswordBody } from "@/api/gen/zod/passwords/passwords.zod.ts";
import { m } from "@/paraglide/messages.js";

// How the password dialog sets a password: reset, without the current one, or change, with it.
export type PasswordMode = "reset" | "change";

// The values of the password dialog's form. currentPassword is sent only to change one.
export type PasswordFormValues = {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
};

// The rules of the password dialog's form: a new password that isn't empty, the same again in the
// confirmation, and, to change one, a current password that isn't empty. There are no other rules,
// as the API has none (feature/password), so that the UI doesn't reject what the API and MCP take.
// The messages are functions, so that they follow the locale at the time of the check.
export function passwordFormSchema(mode: PasswordMode) {
  return SetPasswordBody.extend({
    currentPassword:
      mode === "change"
        ? z.string().min(1, { error: () => m.passwordCurrentRequired() })
        : z.string(),
    newPassword: SetPasswordBody.shape.newPassword.min(1, {
      error: () => m.passwordNewRequired(),
    }),
    confirmPassword: z.string(),
  }).refine(({ newPassword, confirmPassword }) => newPassword === confirmPassword, {
    path: ["confirmPassword"],
    error: () => m.passwordMismatch(),
  });
}
