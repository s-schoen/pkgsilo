import {
  shortFingerprint,
  signingKeyName,
} from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// The select's option for no key, an unsigned repository: a key that no UUID is.
export const unsignedOption = "unsigned";

// An option of a select that picks a repository's signing key: its id, its name and, as the
// option's description, its fingerprint's last 16 hex digits.
export type SigningKeyOption = { id: string; label: string; description?: string };

// The select's options: Unsigned first, then each key. linked is the key that the repository
// links now, which comes after the others where they don't hold it, as an expired key or one the
// actor may not use or read, so that the select shows the current value: undefined for a key that
// the actor can't read, which shows as hidden.
export function signingKeyOptions(
  keys: ReadonlyArray<SigningKeyResponse>,
  linked?: { id: string; key: SigningKeyResponse | undefined },
): Array<SigningKeyOption> {
  const option = (key: SigningKeyResponse): SigningKeyOption => ({
    id: key.id,
    label: signingKeyName(key),
    description: key.fingerprint === undefined ? undefined : shortFingerprint(key.fingerprint),
  });
  const options = [
    { id: unsignedOption, label: m.repositoryUnsigned(), description: m.repositoryUnsignedHint() },
    ...keys.map(option),
  ];
  if (linked !== undefined && !keys.some(({ id }) => id === linked.id)) {
    options.push(
      linked.key === undefined
        ? { id: linked.id, label: m.signingKeyHidden(), description: undefined }
        : option(linked.key),
    );
  }
  return options;
}

// The signingKeyId of a picked option: null for Unsigned.
export function signingKeyIdOfOption(option: string): string | null {
  return option === unsignedOption ? null : option;
}

// The option of a signingKeyId: Unsigned for null.
export function optionOfSigningKeyId(signingKeyId: string | null): string {
  return signingKeyId ?? unsignedOption;
}
