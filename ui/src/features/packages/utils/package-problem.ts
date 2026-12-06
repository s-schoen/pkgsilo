import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's packages that the UI tells apart (feature/package/api).
export const packageProblemTypes = {
  packageNotFound: "https://pkgsilo/problems/package-not-found",
};

// The API's 404 for a package that doesn't exist, or that the actor can't read, which it answers
// alike.
export function isPackageNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === packageProblemTypes.packageNotFound;
}
