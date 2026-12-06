import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's packages that the UI tells apart (feature/package/api).
export const packageProblemTypes = {
  packageNotFound: "https://pkgsilo/problems/package-not-found",
  packageExists: "https://pkgsilo/problems/package-exists",
  packageTooLarge: "https://pkgsilo/problems/package-too-large",
  invalidPackage: "https://pkgsilo/problems/invalid-package",
  packageNotPublished: "https://pkgsilo/problems/package-not-published",
};

// The API's 404 for a package that doesn't exist, or that the actor can't read, which it answers
// alike.
export function isPackageNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === packageProblemTypes.packageNotFound;
}

// The API's 404 for an unpublish from a distribution that the package isn't published in.
export function isPackageNotPublished(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === packageProblemTypes.packageNotPublished;
}

// The API's 409 for an upload whose name, version and architecture another package of the
// repository has, with other bytes.
export function isPackageExists(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === packageProblemTypes.packageExists;
}

// The API's 413 for an upload larger than MAX_PACKAGE_SIZE.
export function isPackageTooLarge(error: unknown): boolean {
  return apiProblem(error).status === 413;
}

// Why the API's 422 rejects an upload that isn't a package of the repository's format, from its
// detail, such as "not an ar archive"; undefined for any other failure.
export function invalidPackageReason(error: unknown): string | undefined {
  const { status, info } = apiProblem(error);
  if (status !== 422 || info?.type !== packageProblemTypes.invalidPackage) {
    return undefined;
  }
  const detail = (info as { detail?: unknown }).detail;
  return typeof detail === "string" ? detail : "";
}
