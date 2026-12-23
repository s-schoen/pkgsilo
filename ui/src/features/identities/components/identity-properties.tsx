import IconAt from "@tabler/icons-react/icons/IconAt";
import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconLock from "@tabler/icons-react/icons/IconLock";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserOff from "@tabler/icons-react/icons/IconUserOff";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { usernameSchema } from "@/features/identities/utils/identity-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { Password } from "@/features/identities/api/password-query.ts";

import styles from "@/features/identities/components/identity-properties.module.css";

type IdentityPropertiesProps = {
  identity: IdentityResponse;
  // Whether the actor may update the username; without, it's plain text.
  canEditUsername: boolean;
  // Saves a changed username, which the user edits in place.
  onSaveUsername: (username: string) => Promise<void>;
  // The identity's password: when it was set, null for none, or undefined, which hides its row, as
  // the actor may not read it or it failed to load (usePassword).
  password?: Password;
};

// An identity's properties in its page's sidebar: its username, which the user edits in place if
// the actor may, since when it's disabled, if it is, whether it has a password and since when, who
// created and last changed it, and when. A field that the actor can't read is absent, and its row
// with it.
export function IdentityProperties({
  identity,
  canEditUsername,
  onSaveUsername,
  password,
}: IdentityPropertiesProps) {
  const { username, disabledAt, createdBy, createdAt, updatedBy, updatedAt } = identity;

  return (
    <PropertyList>
      {username !== undefined && (
        <PropertyItem icon={IconAt} label={m.username()}>
          <InlineTextFieldForm
            value={username}
            schema={usernameSchema}
            label={m.username()}
            isReadOnly={!canEditUsername}
            onSave={onSaveUsername}
          />
        </PropertyItem>
      )}
      {typeof disabledAt === "string" && (
        <PropertyItem icon={IconUserOff} label={m.identityDisabledAt()}>
          <RelativeTime date={disabledAt} />
        </PropertyItem>
      )}
      {password !== undefined && (
        <PropertyItem icon={IconLock} label={m.identityPassword()}>
          {password === null ? (
            m.identityPasswordNotSet()
          ) : (
            <span className={styles.passwordSet}>
              {m.identityPasswordSet()}
              {password.setAt !== undefined && <RelativeTime date={password.setAt} />}
            </span>
          )}
        </PropertyItem>
      )}
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.identityCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.identityCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.identityUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.identityUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
