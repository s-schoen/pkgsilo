import { CreatePolicyBody, PatchPolicyBody } from "@/api/gen/zod/policies/policies.zod.ts";
import { m } from "@/paraglide/messages.js";

// The rules of a policy's fields, as the API's service checks them (feature/policy/service, the
// same NameRules as a group's): the generated schemas check only the types, since the API states
// the rules in descriptions. The messages are functions, so that they follow the locale at the time
// of the check.

// At most 128 characters and no control characters, which include line breaks. The u flag counts
// code points, as the API counts characters, not UTF-16 units.
const namePattern = /^\P{Cc}{0,128}$/u;

// A policy's name: 1 to 128 characters, not all whitespace, without control characters such as
// line breaks.
export const policyNameSchema = PatchPolicyBody.shape.name
  .unwrap()
  .refine((value) => value.trim() !== "", { error: () => m.policyNameRequired() })
  .regex(namePattern, { error: () => m.policyNameInvalid() });

// The most bytes of a policy's source, in UTF-8, as the API counts them (16 KiB).
export const policySourceMaxBytes = 16 * 1024;

const encoder = new TextEncoder();

// A policy's Cedar source: not empty, nor all whitespace, and at most 16 KiB in UTF-8. Only the
// server checks the Cedar itself (422 invalid-policy).
export const policySourceSchema = PatchPolicyBody.shape.source
  .unwrap()
  .refine((value) => value.trim() !== "", { error: () => m.policySourceRequired() })
  .refine((value) => encoder.encode(value).length <= policySourceMaxBytes, {
    error: () => m.policySourceTooLong(),
  });

// A new policy: the generated schema of the create request, with the rules of its fields.
export const createPolicySchema = CreatePolicyBody.extend({
  name: policyNameSchema,
  source: policySourceSchema,
});
