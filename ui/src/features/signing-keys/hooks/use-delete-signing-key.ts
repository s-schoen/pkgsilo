import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { signingKeyName } from "@/features/signing-keys/utils/signing-key-format.ts";
import { isSigningKeyInUse } from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// Deletes a signing key, for its page: it deletes it from signingKeysCollection, which removes it
// at once and sends the delete to the API, and resolves with whether the API deleted it. A failed
// delete rolls the key back. A toast reports the outcome: the deleted key by its name, or why it
// wasn't deleted: a key that a repository links (409 signing-key-in-use) has to be unlinked first,
// which the toast says, since the API doesn't name the repositories, some of which the actor may
// not see; a denied delete (403); any other failure.
export function useDeleteSigningKey() {
  const collection = useDbClient().collection(signingKeysCollection);

  return useCallback(
    async (key: SigningKeyResponse): Promise<boolean> => {
      const name = signingKeyName(key);
      try {
        await collection.delete(key.id).when("settled");
      } catch (error) {
        let title = m.signingKeyDeleteFailed();
        if (isSigningKeyInUse(error)) {
          title = m.signingKeyDeleteInUse({ name });
        } else if (apiProblem(error).status === 403) {
          title = m.signingKeyDeleteForbidden();
        }
        showToast({ title, variant: "danger" });
        return false;
      }
      showToast({ title: m.signingKeyDeleted({ name }), variant: "success" });
      return true;
    },
    [collection],
  );
}
