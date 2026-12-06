import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconClockOff from "@tabler/icons-react/icons/IconClockOff";
import IconHistory from "@tabler/icons-react/icons/IconHistory";
import IconKey from "@tabler/icons-react/icons/IconKey";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { creatorChip, creatorPreview } from "@/features/identities/components/identity-columns.tsx";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";
import type { DataTableColumnDef, DataTablePreview } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";
import type { TablerIcon } from "@tabler/icons-react";

import styles from "@/features/identities/components/api-key-columns.module.css";

// The order of the API keys tab: the newest first.
export const apiKeySorting = [{ id: "createdAt", desc: true }];

// The value of a moment that may never come (null), such as a key's expiry: the table shows no chip
// for a missing value, but "Never" is one.
function presentOrNever(moment: string | null | undefined): string | undefined {
  return moment === null ? "never" : moment;
}

// A chip of a moment, relative to now. The chip can't hold RelativeTime's tooltip, since it's a
// control itself: its card shows the date and the time instead (momentPreview).
function momentChip(date: string, icon: TablerIcon) {
  return (
    <Badge variant="property" icon={icon}>
      {formatRelativeTime(new Date(date), getLocale())}
    </Badge>
  );
}

// The card of a moment's chip: its date and time; none without one.
function momentPreview(moment: (key: KeyResponse) => string | null | undefined) {
  return {
    content: (key) => {
      const date = moment(key);
      return (
        typeof date === "string" && (
          <time dateTime={date}>{formatDateTime(new Date(date), getLocale())}</time>
        )
      );
    },
  } satisfies DataTablePreview<KeyResponse>;
}

// The expiry's chip: when the key expires, "Never", or the "Expired" badge once it has.
function expiryChip(expiresAt: string | null) {
  if (expiresAt === null) {
    return (
      <Badge variant="property" icon={IconClockOff}>
        {m.apiKeyExpiresNever()}
      </Badge>
    );
  }
  if (new Date(expiresAt).getTime() <= Date.now()) {
    return (
      <Badge variant="danger" icon={IconClock}>
        {m.apiKeyExpired()}
      </Badge>
    );
  }
  return momentChip(expiresAt, IconClock);
}

// The columns of the API keys tab: a key icon, the name as the title, and chips for the key's last
// characters, its expiry, its last use, its creator and when it was created. The rows are in
// apiKeySorting's order, which the tab doesn't let the user change. A field that the API leaves out
// shows no chip.
export function apiKeyColumns(byId: IdentitiesById): Array<DataTableColumnDef<KeyResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconKey aria-hidden />,
    },
    {
      id: "name",
      accessorKey: "name",
      meta: { label: m.apiKeyName, placement: "title" },
    },
    {
      id: "keySuffix",
      accessorKey: "keySuffix",
      meta: { label: m.apiKeySuffix, placement: "property" },
      enableSorting: false,
      cell: ({ row }) =>
        row.original.keySuffix !== undefined && (
          <span className={styles.suffix}>
            <Badge variant="property">
              {m.apiKeySuffixValue({ suffix: row.original.keySuffix })}
            </Badge>
          </span>
        ),
    },
    {
      id: "expiresAt",
      accessorFn: ({ expiresAt }) => presentOrNever(expiresAt),
      meta: { label: m.apiKeyExpires, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => row.original.expiresAt !== undefined && expiryChip(row.original.expiresAt),
      preview: momentPreview((key) => key.expiresAt),
    },
    {
      id: "lastUsedAt",
      accessorFn: ({ lastUsedAt }) => presentOrNever(lastUsedAt),
      meta: { label: m.apiKeyLastUsed, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => {
        const { lastUsedAt } = row.original;
        if (lastUsedAt === undefined) {
          return false;
        }
        return lastUsedAt === null ? (
          <Badge variant="property" icon={IconHistory}>
            {m.apiKeyNeverUsed()}
          </Badge>
        ) : (
          momentChip(lastUsedAt, IconHistory)
        );
      },
      preview: momentPreview((key) => key.lastUsedAt),
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: { label: m.apiKeyCreatedBy, placement: "property" },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.apiKeyCreatedAt, placement: "property" },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
      cell: ({ row }) =>
        row.original.createdAt !== undefined &&
        momentChip(row.original.createdAt, IconCalendarPlus),
      preview: momentPreview((key) => key.createdAt),
    },
  ];
}
