import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconSignature from "@tabler/icons-react/icons/IconSignature";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { repositoryFormatInfo } from "@/features/repositories/utils/repository-format.ts";
import { SigningKeyReference } from "@/features/signing-keys/components/signing-key-reference.tsx";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

type RepositoryPropertiesProps = {
  repository: RepositoryResponse;
};

// A repository's properties in its page's sidebar: its format, with the icon of its family of
// distributions, the key that signs it, or Unsigned, who created and last changed it, and when. A field that the actor can't read is
// absent, and its row with it.
export function RepositoryProperties({ repository }: RepositoryPropertiesProps) {
  const { format, signingKeyId, createdBy, createdAt, updatedBy, updatedAt } = repository;

  return (
    <PropertyList>
      {format !== undefined && (
        <PropertyItem icon={repositoryFormatInfo[format].icon} label={m.repositoryFormat()}>
          {repositoryFormatInfo[format].label()}
        </PropertyItem>
      )}
      {signingKeyId !== undefined && (
        <PropertyItem icon={IconSignature} label={m.repositorySigningKey()}>
          {signingKeyId === null ? (
            m.repositoryUnsigned()
          ) : (
            <SigningKeyReference id={signingKeyId} />
          )}
        </PropertyItem>
      )}
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.repositoryCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.repositoryCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.repositoryUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.repositoryUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
