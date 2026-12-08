// How the UI shows a signing key's material: its algorithm and its fingerprint.

// The algorithms that the API names, as people write them; any other shows as the API names it.
const algorithmLabels: Record<string, string> = {
  rsa2048: "RSA-2048",
  rsa3072: "RSA-3072",
  rsa4096: "RSA-4096",
  ed25519: "Ed25519",
};

// The label of an algorithm, such as RSA-4096 for rsa4096.
export function algorithmLabel(algorithm: string): string {
  return algorithmLabels[algorithm] ?? algorithm;
}

// How many hex digits of the fingerprint the short form shows: the long key ID's, which gpg
// prints too.
const shortLength = 16;

// The fingerprint's last 16 hex digits, after an ellipsis, as a list shows it; a fingerprint that
// short or shorter as it is.
export function shortFingerprint(fingerprint: string): string {
  return fingerprint.length <= shortLength ? fingerprint : `…${fingerprint.slice(-shortLength)}`;
}

// The fingerprint in groups of four hex digits, as gpg prints it, so that a reader can compare it.
export function groupedFingerprint(fingerprint: string): string {
  return fingerprint.match(/.{1,4}/g)?.join(" ") ?? fingerprint;
}

// Whether a key whose expiry is expiresAt (null for never) has expired at now.
export function isExpired(expiresAt: string | null, now: number = Date.now()): boolean {
  return expiresAt !== null && new Date(expiresAt).getTime() <= now;
}

// A key's name, or its id where the actor can't read the name.
export function signingKeyName(key: { id: string; name?: string }): string {
  return key.name ?? key.id;
}

// The name of the file that an export downloads: the key's name, as signingKeyName gives it, with
// the extension of armored OpenPGP text.
export function signingKeyFileName(key: { id: string; name?: string }): string {
  return `${signingKeyName(key)}.asc`;
}
