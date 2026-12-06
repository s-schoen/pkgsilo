import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";

import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { m } from "@/paraglide/messages.js";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";

type DistributionPropertiesProps = {
  distribution: DistributionResponse;
};

// A distribution's properties in its page's sidebar: who created it and when. A distribution never
// changes, so there's nothing else. A field that the actor can't read is absent, and its row with
// it.
export function DistributionProperties({ distribution }: DistributionPropertiesProps) {
  const { createdBy, createdAt } = distribution;

  return (
    <PropertyList>
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.repositoryDistributionCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.repositoryDistributionCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
