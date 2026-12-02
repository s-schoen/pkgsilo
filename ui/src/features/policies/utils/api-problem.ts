import { apiProblem } from "@/features/identities/utils/api-problem.ts";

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

// The API's 422 for a source that isn't a valid policy: its detail, which says why in the server's
// words, or an empty string where it has none; undefined for any other failure.
export function invalidPolicyDetail(error: unknown): string | undefined {
  const { status, info } = apiProblem(error);
  if (status !== 422 || info?.type !== policyProblemTypes.invalidPolicy) {
    return undefined;
  }
  const detail = "detail" in info ? info.detail : undefined;
  return typeof detail === "string" ? detail : "";
}
