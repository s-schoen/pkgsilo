import IconAt from "@tabler/icons-react/icons/IconAt";
import IconBox from "@tabler/icons-react/icons/IconBox";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconUser from "@tabler/icons-react/icons/IconUser";
import IconUserCheck from "@tabler/icons-react/icons/IconUserCheck";
import IconUserOff from "@tabler/icons-react/icons/IconUserOff";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { IdentityAvatar } from "@/features/identities/components/identity-avatar.tsx";
import { IdentityCard } from "@/features/identities/components/identity-card.tsx";
import { IdentityTitle } from "@/features/identities/components/identity-title.tsx";
import { PKGSILO_ID, identityName } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { routeHref } from "@/utils/route-href.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type {
  DataTableColumnDef,
  DataTableGroupingOption,
  DataTableOption,
  DataTablePreview,
} from "@/components/ui/data-table";

// The select filters that the list keeps in the URL, by their columns' ids:
// ?status=disabled&createdBy=<id>,<id>.
export const IDENTITY_FILTERS = ["status", "createdBy"] as const;

// The values of the status filter.
type IdentityStatus = "active" | "disabled";

const statusOptions = [
  { value: "active", label: m.identityActive, icon: IconUserCheck },
  { value: "disabled", label: m.identityDisabled, icon: IconUserOff },
] satisfies Array<DataTableOption & { value: IdentityStatus }>;

// The status of an identity, or undefined if the actor can't read whether it's disabled, which
// neither value of the filter matches.
function identityStatus({ disabled }: IdentityResponse): IdentityStatus | undefined {
  if (disabled === undefined) {
    return undefined;
  }
  return disabled ? "disabled" : "active";
}

// The identities of the list by their ids, which resolve a createdBy to its identity.
export type IdentitiesById = ReadonlyMap<string, IdentityResponse>;

// The name of a createdBy or updatedBy: "pkgsilo" for the nil UUID, the identity's name, or
// "Unknown identity" for one that the actor can't read.
function referenceName(id: string, byId: IdentitiesById): string {
  if (id === PKGSILO_ID) {
    return "pkgsilo";
  }
  const identity = byId.get(id);
  return identity === undefined ? m.identityUnknown() : identityName(identity);
}

// The chip of a row's creator, by its name, for the identities list and the API keys tab: none for
// a row without a createdBy.
export function creatorChip(id: string | undefined, byId: IdentitiesById) {
  return (
    id !== undefined && (
      <Badge variant="property" icon={id === PKGSILO_ID ? IconBox : IconUser}>
        {referenceName(id, byId)}
      </Badge>
    )
  );
}

// The preview of a creator's chip: the creator's card, and a link to its page, except for pkgsilo
// or a creator the actor can't read, whose chip opens the row instead.
export function creatorPreview<TData extends { createdBy?: string }>(
  byId: IdentitiesById,
): DataTablePreview<TData> {
  return {
    content: ({ createdBy }) =>
      createdBy !== undefined && (
        <IdentityCard identity={byId.get(createdBy)} isPkgsilo={createdBy === PKGSILO_ID} />
      ),
    href: ({ createdBy }) =>
      createdBy !== undefined && byId.has(createdBy)
        ? routeHref("/identities/$id", { id: createdBy })
        : undefined,
  };
}

// The creator that a list groups a row by: pkgsilo's or a readable identity's id, or undefined for
// a creator that the actor can't know, whether it can't read the creator or the row's createdBy.
// Those form a single group, "Unknown identity".
export function creatorGroup(
  { createdBy }: { createdBy?: string },
  byId: IdentitiesById,
): string | undefined {
  return createdBy !== undefined && (createdBy === PKGSILO_ID || byId.has(createdBy))
    ? createdBy
    : undefined;
}

// The name of a creator's group: undefined is the unknown one's.
function creatorGroupName(value: unknown, byId: IdentitiesById): string {
  return typeof value === "string" ? referenceName(value, byId) : m.identityUnknown();
}

// Orders names in the locale's collation, ignoring case and accents.
export function compareNames(left: string, right: string): number {
  return left.localeCompare(right, getLocale(), { sensitivity: "base" });
}

// The columns of the list: the avatar, the name as the title (with a badge on the signed-in
// identity's and on a disabled one's), and chips for the username, the creator and the last change.
// Status only filters the rows, and Created only orders them. The creator's chip previews the
// creator; the change's previews its date and time.
export function identityColumns({
  byId,
  currentId,
}: {
  byId: IdentitiesById;
  currentId: string | undefined;
}): Array<DataTableColumnDef<IdentityResponse>> {
  return [
    {
      id: "avatar",
      meta: { placement: "leading" },
      cell: ({ row }) => <IdentityAvatar name={identityName(row.original)} />,
    },
    {
      id: "displayName",
      accessorFn: identityName,
      meta: { label: m.identityDisplayName, placement: "title" },
      sortFn: (left, right, columnId) =>
        compareNames(String(left.getValue(columnId)), String(right.getValue(columnId))),
      cell: ({ row }) => (
        <IdentityTitle
          name={identityName(row.original)}
          isYou={row.original.id === currentId}
          isDisabled={row.original.disabled === true}
        />
      ),
    },
    {
      id: "status",
      accessorFn: identityStatus,
      meta: { label: m.identityStatus, filterVariant: "select", options: statusOptions },
      enableGlobalFilter: false,
      enableSorting: false,
    },
    {
      id: "username",
      accessorKey: "username",
      meta: { label: m.username, placement: "property" },
      sortUndefined: "last",
      cell: ({ row }) =>
        row.original.username !== undefined && (
          <Badge variant="property" icon={IconAt}>
            {row.original.username}
          </Badge>
        ),
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: {
        label: m.identityCreatedBy,
        placement: "property",
        filterVariant: "select",
        options: creatorOptions(byId.values(), byId),
      },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      getGroupingValue: (identity) => creatorGroup(identity, byId),
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.identityCreatedAt },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
    },
    {
      id: "updatedAt",
      accessorKey: "updatedAt",
      meta: { label: m.identityUpdatedAt, placement: "property" },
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

// The creators that the Filters popover offers: those of a list's rows, by name, with pkgsilo
// first.
export function creatorOptions(
  rows: Iterable<{ createdBy?: string }>,
  byId: IdentitiesById,
): Array<DataTableOption> {
  const ids = new Set<string>();
  for (const { createdBy } of rows) {
    if (createdBy !== undefined) {
      ids.add(createdBy);
    }
  }
  return [...ids]
    .map((id) => ({
      value: id,
      label: referenceName(id, byId),
      icon: <IdentityAvatar name={referenceName(id, byId)} isPkgsilo={id === PKGSILO_ID} />,
    }))
    .toSorted((left, right) =>
      left.value === PKGSILO_ID
        ? -1
        : right.value === PKGSILO_ID
          ? 1
          : compareNames(left.label, right.label),
    );
}

// The Display popover's Group by of a createdBy column, whose groups show the creator's name and
// avatar.
export function creatorGroupingOption(byId: IdentitiesById): DataTableGroupingOption {
  return {
    id: "createdBy",
    label: m.identityCreatedBy,
    formatValue: (value) => creatorGroupName(value, byId),
    renderIcon: (value) => (
      <IdentityAvatar name={creatorGroupName(value, byId)} isPkgsilo={value === PKGSILO_ID} />
    ),
  };
}

// What the Display popover's Group by offers: the creator.
export function identityGroupingOptions(byId: IdentitiesById): Array<DataTableGroupingOption> {
  return [creatorGroupingOption(byId)];
}
