import { useQuery } from "@tanstack/react-query";

import { passwordQueryOptions } from "@/features/identities/api/password-query.ts";

import type { Password } from "@/features/identities/api/password-query.ts";

// The password of the identity identityId, where canRead (usePasswordPermissions' canReadPassword):
// the password, null for an identity without one, or undefined while it's unknown, as the actor
// may not read it, it's loading or it failed to load. The route's loader has loaded it, so it's
// usually there at once; it doesn't suspend, so that a failure doesn't fail the page. After the
// loader's one attempt has failed, it loads it again, with the retries.
export function usePassword(identityId: string, canRead: boolean): Password | undefined {
  const { data } = useQuery({ ...passwordQueryOptions(identityId), enabled: canRead });
  return canRead ? data : undefined;
}
