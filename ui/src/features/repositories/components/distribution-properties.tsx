import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconUserEdit from "@tabler/icons-react/icons/IconUserEdit";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";
import IconVersions from "@tabler/icons-react/icons/IconVersions";

import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";

type DistributionPropertiesProps = {
  distribution: DistributionResponse;
};

// A distribution's properties in its page's sidebar: how many versions of each package it keeps, or
// All without a limit, who created and last changed it, and when. A field that the actor can't read
// is absent, and its row with it.
export function DistributionProperties({ distribution }: DistributionPropertiesProps) {
  const { maxVersions, createdBy, createdAt, updatedBy, updatedAt } = distribution;

  return (
    <PropertyList>
      {maxVersions !== undefined && (
        <PropertyItem icon={IconVersions} label={m.repositoryDistributionMaxVersions()}>
          {maxVersions === 0
            ? m.repositoryDistributionMaxVersionsAll()
            : new Intl.NumberFormat(getLocale()).format(maxVersions)}
        </PropertyItem>
      )}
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
      {updatedBy !== undefined && (
        <PropertyItem icon={IconUserEdit} label={m.repositoryDistributionUpdatedBy()}>
          <IdentityReference id={updatedBy} />
        </PropertyItem>
      )}
      {updatedAt !== undefined && (
        <PropertyItem icon={IconClock} label={m.repositoryDistributionUpdatedAt()}>
          <RelativeTime date={updatedAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
