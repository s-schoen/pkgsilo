import { useId } from "react";

import { CopyButton } from "@/components/ui/copy-button";
import { groupedFingerprint } from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

import styles from "@/features/signing-keys/components/signing-key-material.module.css";

type SigningKeyMaterialProps = {
  // The key: its fingerprint, user IDs and public key, each absent where the actor can't read it.
  signingKey: Pick<SigningKeyResponse, "fingerprint" | "userIds" | "publicKey">;
};

// What a signing key's page shows of its key material, under the heading "Key": the fingerprint in
// groups of four hex digits, as gpg prints it, the OpenPGP user IDs, and the armored public key,
// which clients import. The fingerprint and the public key each have a copy button, which copies
// the fingerprint without the spaces, as apt's Signed-By takes it. None of them can change; a field
// that the actor can't read leaves its row out, and without any, the section.
export function SigningKeyMaterial({ signingKey }: SigningKeyMaterialProps) {
  const headingId = useId();
  const { fingerprint, userIds, publicKey } = signingKey;

  if (fingerprint === undefined && userIds === undefined && publicKey === undefined) {
    return undefined;
  }
  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <h2 id={headingId} className={styles.heading}>
        {m.signingKeyMaterial()}
      </h2>
      <dl className={styles.list}>
        {fingerprint !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>{m.signingKeyFingerprint()}</dt>
            <dd className={styles.value}>
              <span className={styles.inline}>
                <code className={styles.fingerprint}>{groupedFingerprint(fingerprint)}</code>
                <CopyButton value={fingerprint} label={m.signingKeyCopyFingerprint()} />
              </span>
            </dd>
          </div>
        )}
        {userIds !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>{m.signingKeyUserIds()}</dt>
            <dd className={styles.value}>
              <ul className={styles.userIds}>
                {userIds.map((userId) => (
                  <li key={userId}>{userId}</li>
                ))}
              </ul>
            </dd>
          </div>
        )}
        {publicKey !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>
              <span className={styles.inline}>
                {m.signingKeyPublicKey()}
                <CopyButton value={publicKey} label={m.signingKeyCopyPublicKey()} />
              </span>
            </dt>
            <dd className={styles.value}>
              {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- The block scrolls, so the keyboard needs to reach it to scroll it (axe's scrollable-region-focusable). */}
              <pre className={styles.publicKey} tabIndex={0}>
                {publicKey}
              </pre>
            </dd>
          </div>
        )}
      </dl>
    </section>
  );
}
