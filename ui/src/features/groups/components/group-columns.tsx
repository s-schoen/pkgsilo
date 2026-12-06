import IconClock from "@tabler/icons-react/icons/IconClock";
import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { groupName } from "@/features/groups/utils/group-name.ts";
import {
  compareNames,
  creatorChip,
  creatorGroup,
  creatorGroupingOption,
  creatorOptions,
  creatorPreview,
} from "@/features/identities/components/identity-columns.tsx";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { DataTableColumnDef, DataTableGroupingOption } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The select filters that the list keeps in the URL, by their columns' ids: ?createdBy=<id>,<id>.
export const GROUP_FILTERS = ["createdBy"] as const;

// The columns of the list: a group icon, the name as the title, and chips for the creator and the
// last change. Created only orders the rows. The creator's chip previews the creator; the change's
// previews its date and time. byId resolves the creators; groups are the rows, whose creators the
// Filters popover offers.
export function groupColumns({
  byId,
  groups,
}: {
  byId: IdentitiesById;
  groups: ReadonlyArray<GroupResponse>;
}): Array<DataTableColumnDef<GroupResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconUsersGroup aria-hidden />,
    },
    {
      id: "name",
      accessorFn: groupName,
      meta: { label: m.groupName, placement: "title" },
      sortFn: (left, right, columnId) =>
        compareNames(String(left.getValue(columnId)), String(right.getValue(columnId))),
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: {
        label: m.groupCreatedBy,
        placement: "property",
        filterVariant: "select",
        options: creatorOptions(groups, byId),
      },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      getGroupingValue: (group) => creatorGroup(group, byId),
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.groupCreatedAt },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
    },
    {
      id: "updatedAt",
      accessorKey: "updatedAt",
      meta: { label: m.groupUpdatedAt, placement: "property" },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
      cell: ({ row }) =>
        row.original.updatedAt !== undefined && (
          <Badge variant="property" icon={IconClock}>
            {formatRelativeTime(new Date(row.original.updatedAt), getLocale())}
          </Badge>
        ),
      // The chip can't hold RelativeTime's tooltip, since it's a control itself: its card shows
      // the date and the time instead.
      preview: {
        content: ({ updatedAt }) =>
          updatedAt !== undefined && (
            <time dateTime={updatedAt}>{formatDateTime(new Date(updatedAt), getLocale())}</time>
          ),
      },
    },
  ];
}

// What the Display popover's Group by offers: the creator.
export function groupGroupingOptions(byId: IdentitiesById): Array<DataTableGroupingOption> {
  return [creatorGroupingOption(byId)];
}
