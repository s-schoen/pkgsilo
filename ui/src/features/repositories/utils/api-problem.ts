import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's repositories that the UI tells apart (feature/repository/api).
export const repositoryProblemTypes = {
  repositoryNotFound: "https://pkgsilo/problems/repository-not-found",
  repositoryNameTaken: "https://pkgsilo/problems/repository-name-taken",
  distributionNameTaken: "https://pkgsilo/problems/distribution-name-taken",
  distributionNotFound: "https://pkgsilo/problems/distribution-not-found",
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

// The API's 409 for a name that another distribution of the repository has.
export function isDistributionNameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === repositoryProblemTypes.distributionNameTaken;
}

// The API's 404 for a distribution that the repository doesn't have.
export function isDistributionNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === repositoryProblemTypes.distributionNotFound;
}
