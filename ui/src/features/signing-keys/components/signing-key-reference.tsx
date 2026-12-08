import { eq, useLiveQuery } from "@tanstack/react-db";

import { Link } from "@/components/ui/link";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import {
  shortFingerprint,
  signingKeyName,
} from "@/features/signing-keys/utils/signing-key-format.ts";
import { useRoutePreload } from "@/hooks/use-route-preload.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

import styles from "@/features/signing-keys/components/signing-key-reference.module.css";

type SigningKeyReferenceProps = {
  // The id that a repository's signingKeyId holds.
  id: string;
};

// The signing key that an object links, such as the one that signs a repository: its name, a link
// to its page, with its fingerprint's last 16 hex digits after it, from signingKeysCollection.
// A key that isn't there, since the actor can't read it, shows as "Hidden key", which doesn't link:
// the object is still signed, so it never reads as unsigned.
export function SigningKeyReference({ id }: SigningKeyReferenceProps) {
  const { data: signingKey } = useLiveQuery((q) =>
    q
      .from({ key: signingKeysCollection })
      .where(({ key: row }) => eq(row.id, id))
      .findOne(),
  );

  if (signingKey === undefined) {
    return <span className={styles.reference}>{m.signingKeyHidden()}</span>;
  }
  return <ReferenceLink signingKey={signingKey} />;
}

// A reference to a key's page, which preloads it on the user's intent. A fingerprint that the actor
// can't read is left out.
function ReferenceLink({ signingKey }: { signingKey: SigningKeyResponse }) {
  const href = routeHref("/signing-keys/$id", { id: signingKey.id });
  const preloadProps = useRoutePreload(href);
  const { fingerprint } = signingKey;

  return (
    <span className={styles.reference}>
      <Link variant="secondary" href={href} {...preloadProps}>
        {signingKeyName(signingKey)}
      </Link>
      {fingerprint !== undefined && (
        <span className={styles.fingerprint} title={fingerprint}>
          {shortFingerprint(fingerprint)}
        </span>
      )}
    </span>
  );
}
