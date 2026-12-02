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
