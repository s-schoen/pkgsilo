// The problem types of the API's identities that the UI tells apart (feature/identity/api).
export const problemTypes = {
  identityNotFound: "https://pkgsilo/problems/identity-not-found",
  usernameTaken: "https://pkgsilo/problems/username-taken",
  invalidBody: "https://pkgsilo/problems/invalid-body",
};

// The parts of the generated client's error that tell the failures apart: the response's status,
// its problem's type and the members of the request body that its errors point to.
export type ApiProblem = {
  status?: number;
  info?: { type?: string; errors?: ReadonlyArray<{ pointer?: string }> };
};

export function apiProblem(error: unknown): ApiProblem {
  return typeof error === "object" && error !== null ? error : {};
}

// The API's 404 for an identity that doesn't exist, or that the actor can't read, which it answers
// alike.
export function isIdentityNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === problemTypes.identityNotFound;
}

// The API's 409 for a username that another identity has.
export function isUsernameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === problemTypes.usernameTaken;
}

// The members of the request body that the API's 422 invalid-body points to, as "name" for
// "#/name"; none for any other failure.
export function invalidBodyMembers(error: unknown): Array<string> {
  const { status, info } = apiProblem(error);
  if (status !== 422 || info?.type !== problemTypes.invalidBody) {
    return [];
  }
  return (info.errors ?? []).flatMap(({ pointer }) =>
    pointer?.startsWith("#/") ? [pointer.slice(2)] : [],
  );
}

// The API's 422 for a password change whose current password is missing or wrong
// (feature/password/api), which points to the request body's currentPassword.
export function isCurrentPasswordRejected(error: unknown): boolean {
  return invalidBodyMembers(error).includes("currentPassword");
}
