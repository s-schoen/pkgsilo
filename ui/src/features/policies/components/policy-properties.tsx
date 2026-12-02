import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { m } from "@/paraglide/messages.js";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

type PolicyPropertiesProps = {
  policy: PolicyResponse;
};

// A policy's properties in its page's sidebar: who created and last changed it, and when. A field
// that the actor can't read is absent, and its row with it.
export function PolicyProperties({ policy }: PolicyPropertiesProps) {
  const { createdBy, createdAt, updatedBy, updatedAt } = policy;

  return (
    <PropertyList>
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.policyCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.policyCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.policyUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.policyUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
