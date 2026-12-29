import { adminId, idOf } from "@/mocks/identities-data.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// A signing key as the mock API stores it: the API's SigningKeyResponse, every field set, with the
// armored private key that an export answers.
export type SigningKeyRecord = Required<Omit<SigningKeyResponse, "allowedActions">> & {
  privateKey: string;
};

// The armor of a key block of type (PUBLIC or PRIVATE) whose body is a placeholder, not a key:
// the mock can't make or parse OpenPGP keys, so its armored texts only look like keys. The body's
// line names the fingerprint, so that each key's texts differ, and gpg refuses them.
export function placeholderArmor(type: "PUBLIC" | "PRIVATE", fingerprint: string): string {
  const begin = `-----BEGIN PGP ${type} KEY BLOCK-----`;
  const end = `-----END PGP ${type} KEY BLOCK-----`;
  return `${begin}\n\nmock+${type.toLowerCase()}+key+${fingerprint}\n=MOCK\n${end}\n`;
}

// The record of a key with fingerprint, its armored texts placeholders.
function fixedKey(
  key: Omit<SigningKeyRecord, "publicKey" | "privateKey"> & { fingerprint: string },
): SigningKeyRecord {
  return {
    ...key,
    publicKey: placeholderArmor("PUBLIC", key.fingerprint),
    privateKey: placeholderArmor("PRIVATE", key.fingerprint),
  };
}

// Two weeks from when the page loads, to the second, as the API answers a time.
const inTwoWeeks = new Date(Date.now() + 14 * 24 * 60 * 60 * 1000)
  .toISOString()
  .replace(/\.\d{3}Z$/, "Z");

// The signing keys that the mock API starts with, on every page load: a key that pkgsilo generated
// and that never expires, which the repositories internal and public link (repositories-data.ts),
// an imported RSA-2048 key with several user IDs that expires before apt's cut-off for RSA-2048,
// a generated key that expired, which the repository nightly still links, and one that expires in
// two weeks, whenever the page loads, which the repository partners links. They're in the order the
// API lists them: by creation, then by id.
export const fixedSigningKeys: ReadonlyArray<SigningKeyRecord> = [
  fixedKey({
    id: "00000000-0000-4000-8000-000000000601",
    name: "releases",
    description: `Signs the *internal* and *public* repositories.

> Owned by the release team: ask them before you export it.`,
    fingerprint: "3F2A9C41D07B6E58A1C49E2D75B0F36C8E14A9D2",
    algorithm: "rsa4096",
    userIds: ["Example Releases <releases@example.org>"],
    expiresAt: null,
    origin: "generated",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-06T09:50:00Z",
    updatedAt: "2026-01-06T09:50:00Z",
  }),
  fixedKey({
    id: "00000000-0000-4000-8000-000000000602",
    name: "legacy",
    description: "The key of the old archive server, imported to keep its clients working.",
    fingerprint: "B7E1045C29A8D3F6E0917B4C5D2A8E63F1C0B947",
    algorithm: "rsa2048",
    userIds: ["Example Archive <archive@example.org>", "Example Archive (old) <ops@example.org>"],
    expiresAt: "2029-12-31T00:00:00Z",
    origin: "imported",
    createdBy: idOf("grace.hopper"),
    updatedBy: idOf("barbara.liskov"),
    createdAt: "2026-02-11T14:00:00Z",
    updatedAt: "2026-04-20T08:30:00Z",
  }),
  fixedKey({
    id: "00000000-0000-4000-8000-000000000603",
    name: "nightly-2025",
    description: "",
    fingerprint: "06D9F2B87A3E41C5B9E8027D4F6A1C3E95B2D708",
    algorithm: "rsa4096",
    userIds: ["Example Nightly"],
    expiresAt: "2026-06-30T00:00:00Z",
    origin: "generated",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-03-01T12:00:00Z",
    updatedAt: "2026-03-01T12:00:00Z",
  }),
  fixedKey({
    id: "00000000-0000-4000-8000-000000000604",
    name: "partners",
    description: "Signs the repository for partners. Renewed every year.",
    fingerprint: "9A4D17E0C5B2836F1E7DA90B64C8F2513D0E7BA6",
    algorithm: "rsa4096",
    userIds: ["Example Partners <partners@example.org>"],
    expiresAt: inTwoWeeks,
    origin: "generated",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-04-02T07:00:00Z",
    updatedAt: "2026-04-02T07:00:00Z",
  }),
];
