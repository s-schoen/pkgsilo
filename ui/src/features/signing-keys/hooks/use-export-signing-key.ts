import { useCallback } from "react";

import { exportSigningKey } from "@/api/gen/client/signing-keys/signing-keys.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { signingKeyFileName } from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

// Saves text as a file named fileName through the browser's download, from a blob URL, so that the
// private key goes from the API's response to the file without another request.
function download(text: string, fileName: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "application/pgp-keys" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = fileName;
  link.click();
  URL.revokeObjectURL(url);
}

// Exports a signing key's private key, for its page: it asks the API for the armored, unprotected
// key (POST /signing-keys/{id}/export) and downloads it as <name>.asc, which a toast confirms. A
// failure, a denied export (403) too, shows a toast and rejects, so that the confirmation stays
// open. A denied export refreshes the permissions and the keys by itself (invalidateOnForbidden).
export function useExportSigningKey() {
  return useCallback(async (key: SigningKeyResponse) => {
    const fileName = signingKeyFileName(key);
    try {
      const response = await exportSigningKey(key.id);
      const { privateKey } = response.data.data;
      if (privateKey === undefined) {
        throw new Error("the export holds no private key");
      }
      download(privateKey, fileName);
    } catch (error) {
      showToast({
        title:
          apiProblem(error).status === 403
            ? m.signingKeyExportForbidden()
            : m.signingKeyExportFailed(),
        variant: "danger",
      });
      throw error;
    }
    showToast({ title: m.signingKeyExported({ file: fileName }), variant: "success" });
  }, []);
}
