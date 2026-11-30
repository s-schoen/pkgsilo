import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { m } from "@/paraglide/messages.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

type GroupPropertiesProps = {
  group: GroupResponse;
};

// A group's properties in its page's sidebar: who created and last changed it, and when. A field
// that the actor can't read is absent, and its row with it.
export function GroupProperties({ group }: GroupPropertiesProps) {
  const { createdBy, createdAt, updatedBy, updatedAt } = group;

  return (
    <PropertyList>
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.groupCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.groupCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.groupUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.groupUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
