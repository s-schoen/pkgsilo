import IconAt from "@tabler/icons-react/icons/IconAt";
import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { memberKey } from "@/features/groups/api/group-members-collection.ts";
import { IdentityAvatar } from "@/features/identities/components/identity-avatar.tsx";
import { creatorChip, creatorPreview } from "@/features/identities/components/identity-columns.tsx";
import { IdentityTitle } from "@/features/identities/components/identity-title.tsx";
import { identityName } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The order of the members tab: in the order they were added, the oldest first.
export const memberSorting = [{ id: "createdAt", desc: false }];

// A member's name: its identity's (identityName), or its id where the actor can't read the
// identity, since the API lists every member of a group whose members the actor may read.
export function memberName(member: MemberResponse, byId: IdentitiesById): string {
  const identity = byId.get(memberKey(member));
  return identity === undefined ? memberKey(member) : identityName(identity);
}

// The columns of the members tab: the identity's avatar, its name as the title (with a badge on the
// signed-in identity's and on a disabled one's), and chips for its username, who added it and when. The rows are in
// memberSorting's order, which the tab doesn't let the user change. byId resolves the members'
// identities and who added them; currentId is the signed-in identity's.
export function memberColumns({
  byId,
  currentId,
}: {
  byId: IdentitiesById;
  currentId: string | undefined;
}): Array<DataTableColumnDef<MemberResponse>> {
  return [
    {
      id: "avatar",
      meta: { placement: "leading" },
      cell: ({ row }) => <IdentityAvatar name={memberName(row.original, byId)} />,
    },
    {
      id: "name",
      accessorFn: (member) => memberName(member, byId),
      meta: { label: m.groupMemberName, placement: "title" },
      cell: ({ row }) => (
        <IdentityTitle
          name={memberName(row.original, byId)}
          isYou={memberKey(row.original) === currentId}
          isDisabled={byId.get(memberKey(row.original))?.disabled === true}
        />
      ),
    },
    {
      id: "username",
      accessorFn: (member) => byId.get(memberKey(member))?.username,
      meta: { label: m.username, placement: "property" },
      enableSorting: false,
      cell: ({ row }) => {
        const username = byId.get(memberKey(row.original))?.username;
        return (
          username !== undefined && (
            <Badge variant="property" icon={IconAt}>
              {username}
            </Badge>
          )
        );
      },
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: { label: m.groupMemberAddedBy, placement: "property" },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.groupMemberAddedAt, placement: "property" },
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
