import { useLiveQuery } from "@tanstack/react-db";

import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { useSigningKeyPermissions } from "@/features/signing-keys/hooks/use-signing-key-permissions.ts";
import { isExpired } from "@/features/signing-keys/utils/signing-key-format.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// The signing keys that the signed-in identity may link an object to, such as a repository, in the
// list's order: those it may read and use (signingKey:use) that haven't expired. A key whose expiry
// it can't read counts as unexpired, so that it's offered, and the API decides.
export function useUsableSigningKeys(): Array<SigningKeyResponse> {
  const permissions = useSigningKeyPermissions();
  const { data } = useLiveQuery((q) =>
    q.from({ key: signingKeysCollection }).orderBy(({ key }) => key.position),
  );

  return data.filter(
    (key) =>
      permissions.of(key).canUse && (key.expiresAt === undefined || !isExpired(key.expiresAt)),
  );
}
