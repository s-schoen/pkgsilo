import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's groups that the UI tells apart (feature/group/api).
export const groupProblemTypes = {
  groupNotFound: "https://pkgsilo/problems/group-not-found",
  groupNameTaken: "https://pkgsilo/problems/group-name-taken",
  memberNotFound: "https://pkgsilo/problems/member-not-found",
};

// The API's 404 for removing an identity that isn't a member of the group.
export function isMemberNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === groupProblemTypes.memberNotFound;
}

// The API's 404 for a group that doesn't exist, or that the actor can't read, which it answers
// alike.
export function isGroupNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === groupProblemTypes.groupNotFound;
}

// The API's 409 for a name that another group has.
export function isGroupNameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === groupProblemTypes.groupNameTaken;
}
