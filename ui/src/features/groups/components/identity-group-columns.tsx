import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";

import { groupName } from "@/features/groups/utils/group-name.ts";
import {
  compareNames,
  creatorChip,
  creatorPreview,
} from "@/features/identities/components/identity-columns.tsx";
import { m } from "@/paraglide/messages.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The order of an identity's Groups tab: by name, since the collection keeps its groups by their ids,
// which are random.
export const identityGroupSorting = [{ id: "name", desc: false }];

// The columns of an identity's Groups tab: a group icon, the name as the title, and chips for the
// creator and the creation. The tab is read-only, so the columns have no filters or grouping, and the
// rows keep identityGroupSorting's order. byId resolves the creators.
export function identityGroupColumns({
  byId,
}: {
  byId: IdentitiesById;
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
      meta: { label: m.groupCreatedBy, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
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
  ];
}
