import { useDbClient } from "@tanstack/react-db";
import { useCallback } from "react";

import { InlineEditError } from "@/components/ui/inline-edit";
import { showToast } from "@/components/ui/toast";
import { apiProblem, invalidBodyMembers } from "@/features/identities/utils/api-problem.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import {
  isSigningKeyExpiryUnchangeable,
  isSigningKeyNameTaken,
} from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";

// The fields of a signing key that its page changes, with their values: the name in place, the
// description in its editor, the expiry in its dialog, as an ISO time or null for never.
export type SigningKeyFieldValues = {
  name: string;
  description: string;
  expiresAt: string | null;
};

export type SigningKeyField = keyof SigningKeyFieldValues;

// The message for a value of each field that the API rejects as a body (422 invalid-body). The
// API rejects an expiry that isn't in the future, as one that passed while the request was on its
// way.
const invalidMessages: Record<SigningKeyField, () => string> = {
  name: m.signingKeyNameInvalid,
  description: m.signingKeyDescriptionInvalid,
  expiresAt: m.signingKeyExpiresOnPast,
};

// Saves one field of the signing key with this id, for its page's InlineTextFieldForm,
// description editor and expiry dialog: it changes the field in signingKeysCollection, which shows
// the change at once, the list too, and patches only that field; the API's answer then brings the
// refreshed public key of a changed expiry. A taken name, a value that the API rejects as a body
// (422) or an expiry that the key can't change, since pkgsilo doesn't hold its primary key's
// private key, rejects with InlineEditError, which keeps the field in edit mode and shows the
// message on it; any other failure, a denied change (403) too, shows a toast and rejects, as the
// collection's change rolls back. A denied change refreshes the permissions and the keys by itself
// (invalidateOnForbidden).
export function useSaveSigningKeyField(id: string) {
  const collection = useDbClient().collection(signingKeysCollection);

  return useCallback(
    async <F extends SigningKeyField>(field: F, value: SigningKeyFieldValues[F]) => {
      const transaction = collection.update(id, (draft) => {
        Object.assign(draft, { [field]: value });
      });
      try {
        await transaction.when("settled");
      } catch (error) {
        if (field === "name" && isSigningKeyNameTaken(error)) {
          throw new InlineEditError(m.signingKeyNameTaken(), { cause: error });
        }
        if (field === "expiresAt" && isSigningKeyExpiryUnchangeable(error)) {
          throw new InlineEditError(m.signingKeyExpiryUnchangeable(), { cause: error });
        }
        if (invalidBodyMembers(error).includes(field)) {
          throw new InlineEditError(invalidMessages[field](), { cause: error });
        }
        const { status } = apiProblem(error);
        showToast({
          title: status === 403 ? m.signingKeySaveForbidden() : m.signingKeySaveFailed(),
          variant: "danger",
        });
        throw error;
      }
    },
    [collection, id],
  );
}
