import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { Badge } from "@/components/ui/badge";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { displayNameSchema } from "@/features/identities/utils/identity-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

import styles from "@/features/identities/components/identity-page-title.module.css";

type IdentityPageTitleProps = {
  identity: IdentityResponse;
  // Whether the actor may update the display name; without, it's plain text.
  canEditDisplayName: boolean;
  // Saves a changed display name, which the user edits in place.
  onSaveDisplayName: (displayName: string) => Promise<void>;
};

// The title of an identity's page: its display name, which the user edits in place if the actor
// may, and the "Disabled" badge after it on a disabled identity's. Without a readable display name,
// it falls back to the username or the id, which isn't the display name to edit.
export function IdentityPageTitle({
  identity,
  canEditDisplayName,
  onSaveDisplayName,
}: IdentityPageTitleProps) {
  return (
    <div className={styles.title}>
      <div className={styles.name}>
        {identity.displayName === undefined ? (
          <h1>{identityName(identity)}</h1>
        ) : (
          <InlineTextFieldForm
            value={identity.displayName}
            schema={displayNameSchema}
            label={m.identityDisplayName()}
            placeholder={m.identityDisplayName()}
            variant="title"
            isReadOnly={!canEditDisplayName}
            onSave={onSaveDisplayName}
          />
        )}
      </div>
      {identity.disabled === true && <Badge variant="warning">{m.identityDisabled()}</Badge>}
    </div>
  );
}
