import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's repositories that the UI tells apart (feature/repository/api).
export const repositoryProblemTypes = {
  repositoryNotFound: "https://pkgsilo/problems/repository-not-found",
  repositoryNameTaken: "https://pkgsilo/problems/repository-name-taken",
};

// The API's 404 for a repository that doesn't exist, or that the actor can't read, which it
// answers alike.
export function isRepositoryNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === repositoryProblemTypes.repositoryNotFound;
}

// The API's 409 for a name that another repository has, of either format.
export function isRepositoryNameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === repositoryProblemTypes.repositoryNameTaken;
}
