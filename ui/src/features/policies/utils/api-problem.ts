import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";

// The problem types of the API's policies that the UI tells apart (feature/policy/api).
export const policyProblemTypes = {
  policyNotFound: "https://pkgsilo/problems/policy-not-found",
  policyNameTaken: "https://pkgsilo/problems/policy-name-taken",
  invalidPolicy: "https://pkgsilo/problems/invalid-policy",
};

// The API's 404 for a policy that doesn't exist, or that the actor can't read, which it answers
// alike.
export function isPolicyNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === policyProblemTypes.policyNotFound;
}

// The API's 409 for a name that another policy has.
export function isPolicyNameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === policyProblemTypes.policyNameTaken;
}

// The fixed start of the detail of the API's 422 for an invalid policy, which the reason follows
// (feature/policy/api/errors.go).
const invalidPolicyPrefix = "The policy is invalid: ";

// The API's 422 for a source that isn't a valid policy: the reason that its detail gives, in the
// server's words and without the detail's fixed, English start, which a message replaces; an empty
// string where it gives none; undefined for any other failure.
export function invalidPolicyReason(error: unknown): string | undefined {
  const { status, info } = apiProblem(error);
  if (status !== 422 || info?.type !== policyProblemTypes.invalidPolicy) {
    return undefined;
  }
  const detail = "detail" in info ? info.detail : undefined;
  if (typeof detail !== "string") {
    return "";
  }
  return detail.startsWith(invalidPolicyPrefix) ? detail.slice(invalidPolicyPrefix.length) : detail;
}

// The message for a source that the API rejects as an invalid policy, with its reason
// (invalidPolicyReason) where it gives one.
export function invalidSourceMessage(reason: string): string {
  return reason === "" ? m.policySourceInvalid() : m.policySourceInvalidReason({ reason });
}
