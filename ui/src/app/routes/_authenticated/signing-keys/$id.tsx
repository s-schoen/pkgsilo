import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { SigningKeyPage } from "@/features/signing-keys/components/signing-key-page.tsx";
import { loadCollection } from "@/lib/load-collection.ts";

// A signing key's page, with the identities that resolve who created and changed it. A key that
// isn't in the collection, since it doesn't exist or the actor can't read it, is a page that
// doesn't exist, which SigningKeyPage renders.
export const Route = createFileRoute("/_authenticated/signing-keys/$id")({
  loader: async ({ context }) => {
    await Promise.all([
      loadCollection(context.dbClient.collection(signingKeysCollection)),
      loadCollection(context.dbClient.collection(identitiesCollection)),
    ]);
  },
  component: SigningKeyPage,
  notFoundComponent: NotFound,
});
