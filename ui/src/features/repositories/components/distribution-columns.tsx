import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconStack2 from "@tabler/icons-react/icons/IconStack2";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { creatorChip, creatorPreview } from "@/features/identities/components/identity-columns.tsx";
import { distributionKey } from "@/features/repositories/api/repository-distributions-collection.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The order of the distributions tab: in the order they were created, the oldest first.
export const distributionSorting = [{ id: "createdAt", desc: false }];

// The columns of the distributions tab: a distribution icon, the name as the title, and chips for
// who created it and when. The rows are in distributionSorting's order, which the tab doesn't let
// the user change. byId resolves who created them.
export function distributionColumns({
  byId,
}: {
  byId: IdentitiesById;
}): Array<DataTableColumnDef<DistributionResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconStack2 aria-hidden />,
    },
    {
      id: "name",
      accessorFn: distributionKey,
      meta: { label: m.repositoryDistributionName, placement: "title" },
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: { label: m.repositoryDistributionCreatedBy, placement: "property" },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.repositoryDistributionCreatedAt, placement: "property" },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
      cell: ({ row }) =>
        row.original.createdAt !== undefined && (
          <Badge variant="property" icon={IconCalendarPlus}>
            {formatRelativeTime(new Date(row.original.createdAt), getLocale())}
          </Badge>
        ),
      // The chip can't hold RelativeTime's tooltip, since it's a control itself: its card shows
      // the date and the time instead.
      preview: {
        content: ({ createdAt }) =>
          createdAt !== undefined && (
            <time dateTime={createdAt}>{formatDateTime(new Date(createdAt), getLocale())}</time>
          ),
      },
    },
  ];
}
