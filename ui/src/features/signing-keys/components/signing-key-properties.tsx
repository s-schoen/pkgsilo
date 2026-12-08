import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconCpu from "@tabler/icons-react/icons/IconCpu";
import IconFileImport from "@tabler/icons-react/icons/IconFileImport";
import IconHourglass from "@tabler/icons-react/icons/IconHourglass";
import IconSparkles from "@tabler/icons-react/icons/IconSparkles";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { Badge } from "@/components/ui/badge";
import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { algorithmLabel, isExpired } from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

import styles from "@/features/signing-keys/components/signing-key-properties.module.css";

type SigningKeyPropertiesProps = {
  signingKey: SigningKeyResponse;
};

// The key's expiry: "Never", or when it expires, relative to now, with the "Expired" badge once it
// has.
function Expiry({ expiresAt }: { expiresAt: string | null }) {
  if (expiresAt === null) {
    return m.signingKeyExpiresNever();
  }
  if (!isExpired(expiresAt)) {
    return <RelativeTime date={expiresAt} />;
  }
  return (
    <span className={styles.expired}>
      <RelativeTime date={expiresAt} />
      <Badge variant="danger">{m.signingKeyExpired()}</Badge>
    </span>
  );
}

// A signing key's properties in its page's sidebar: its algorithm, when it expires, whether pkgsilo
// generated or imported it, who created and last changed it, and when. A field that the actor
// can't read is absent, and its row with it.
export function SigningKeyProperties({ signingKey }: SigningKeyPropertiesProps) {
  const { algorithm, expiresAt, origin, createdBy, createdAt, updatedBy, updatedAt } = signingKey;

  return (
    <PropertyList>
      {algorithm !== undefined && (
        <PropertyItem icon={IconCpu} label={m.signingKeyAlgorithm()}>
          {algorithmLabel(algorithm)}
        </PropertyItem>
      )}
      {expiresAt !== undefined && (
        <PropertyItem icon={IconHourglass} label={m.signingKeyExpires()}>
          <Expiry expiresAt={expiresAt} />
        </PropertyItem>
      )}
      {origin !== undefined && (
        <PropertyItem
          icon={origin === "imported" ? IconFileImport : IconSparkles}
          label={m.signingKeyOrigin()}
        >
          {origin === "imported" ? m.signingKeyOriginImported() : m.signingKeyOriginGenerated()}
        </PropertyItem>
      )}
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.signingKeyCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.signingKeyCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.signingKeyUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.signingKeyUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
