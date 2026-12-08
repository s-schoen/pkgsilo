import { apiProblem } from "@/features/identities/utils/api-problem.ts";

// The problem types of the API's signing keys that the UI tells apart (feature/signingkey/api).
export const signingKeyProblemTypes = {
  signingKeyNotFound: "https://pkgsilo/problems/signing-key-not-found",
  signingKeyNameTaken: "https://pkgsilo/problems/signing-key-name-taken",
  signingKeyExists: "https://pkgsilo/problems/signing-key-exists",
  signingKeyInUse: "https://pkgsilo/problems/signing-key-in-use",
  invalidSigningKey: "https://pkgsilo/problems/invalid-signing-key",
  signingKeyExpired: "https://pkgsilo/problems/signing-key-expired",
  signingKeyExpiryUnchangeable: "https://pkgsilo/problems/signing-key-expiry-unchangeable",
};

// The API's 404 for a signing key that doesn't exist, or that the actor can't read, which it
// answers alike.
export function isSigningKeyNotFound(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 404 && info?.type === signingKeyProblemTypes.signingKeyNotFound;
}

// The API's 409 for a name that another signing key has.
export function isSigningKeyNameTaken(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === signingKeyProblemTypes.signingKeyNameTaken;
}

// The API's 409 for an import whose fingerprint another signing key has, even one that the actor
// can't read.
export function isSigningKeyExists(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === signingKeyProblemTypes.signingKeyExists;
}

// The API's 409 for a delete of a key that a repository links.
export function isSigningKeyInUse(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 409 && info?.type === signingKeyProblemTypes.signingKeyInUse;
}

// The API's 422 for a repository that would link a key that has expired.
export function isSigningKeyExpired(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 422 && info?.type === signingKeyProblemTypes.signingKeyExpired;
}

// The API's 422 for a change of the expiry of a key whose primary key's private key pkgsilo
// doesn't hold, only that of a subkey, so that no expiry can be set.
export function isSigningKeyExpiryUnchangeable(error: unknown): boolean {
  const { status, info } = apiProblem(error);
  return status === 422 && info?.type === signingKeyProblemTypes.signingKeyExpiryUnchangeable;
}

// Why the API's 422 rejects an imported key that can't sign repositories, from its detail, such as
// "the key is revoked"; undefined for any other failure.
export function invalidSigningKeyReason(error: unknown): string | undefined {
  const { status, info } = apiProblem(error);
  if (status !== 422 || info?.type !== signingKeyProblemTypes.invalidSigningKey) {
    return undefined;
  }
  const detail = (info as { detail?: unknown }).detail;
  return typeof detail === "string" ? detail : "";
}
