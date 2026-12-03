import type { z } from "zod/v4";

// At most 128 characters and no control characters, which include line breaks. The u flag counts
// code points, as the API counts characters, not UTF-16 units.
const namePattern = /^\P{Cc}{0,128}$/u;

// The messages of a name's rules, as functions, so that they follow the locale at the time of the
// check: required for an empty or blank name, invalid for one that breaks the other rules.
export type NameMessages = {
  required: () => string;
  invalid: () => string;
};

// The name schema of a resource that the API names by its shared rules, as a group's and a policy's
// NameRules (feature/group/service, feature/policy/service): schema, the generated string schema
// of its name, with 1 to 128 characters, not all whitespace, and without control characters such as
// line breaks.
export function nameSchema(schema: z.ZodString, messages: NameMessages): z.ZodString {
  return schema
    .refine((value) => value.trim() !== "", { error: messages.required })
    .regex(namePattern, { error: messages.invalid });
}
