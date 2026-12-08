import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { SigningKeyPage } from "@/features/signing-keys/components/signing-key-page.tsx";

// A signing key's page, with the identities that resolve who created and changed it. A key that
// isn't in the collection, since it doesn't exist or the actor can't read it, is a page that
// doesn't exist, which SigningKeyPage renders.
export const Route = createFileRoute("/_authenticated/signing-keys/$id")({
  loader: async ({ context }) => {
    await Promise.all([
      context.dbClient.collection(signingKeysCollection).preload(),
      context.dbClient.collection(identitiesCollection).preload(),
    ]);
  },
  component: SigningKeyPage,
  notFoundComponent: NotFound,
});
