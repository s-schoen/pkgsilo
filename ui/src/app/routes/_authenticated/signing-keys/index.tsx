import { createFileRoute } from "@tanstack/react-router";

import { dataTableSearchSchema } from "@/components/ui/data-table";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { SIGNING_KEY_FILTERS } from "@/features/signing-keys/components/signing-key-columns.tsx";
import { SigningKeysPage } from "@/features/signing-keys/components/signing-keys-page.tsx";
import { loadCollection } from "@/lib/load-collection.ts";

// The signing keys.
export const Route = createFileRoute("/_authenticated/signing-keys/")({
  validateSearch: dataTableSearchSchema({ filters: SIGNING_KEY_FILTERS }),
  loader: async ({ context }) => {
    await loadCollection(context.dbClient.collection(signingKeysCollection));
  },
  component: SigningKeysPage,
});
