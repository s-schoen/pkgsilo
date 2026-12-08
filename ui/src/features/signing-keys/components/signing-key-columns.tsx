import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconClockOff from "@tabler/icons-react/icons/IconClockOff";
import IconCpu from "@tabler/icons-react/icons/IconCpu";
import IconFingerprint from "@tabler/icons-react/icons/IconFingerprint";
import IconSignature from "@tabler/icons-react/icons/IconSignature";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { compareNames } from "@/features/identities/components/identity-columns.tsx";
import {
  algorithmLabel,
  groupedFingerprint,
  isExpired,
  shortFingerprint,
} from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { DataTableColumnDef, DataTablePreview } from "@/components/ui/data-table";
import type { SigningKeyRow } from "@/features/signing-keys/api/signing-keys-collection.ts";
import type { TablerIcon } from "@tabler/icons-react";

import styles from "@/features/signing-keys/components/signing-key-columns.module.css";

// The select filters that the list keeps in the URL: none, since the search finds a key by its
// name or fingerprint.
export const SIGNING_KEY_FILTERS = [] as const;

// A key's name, or its id where the actor can't read the name.
function signingKeyName(key: SigningKeyRow): string {
  return key.name ?? key.id;
}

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
function momentPreview(moment: (key: SigningKeyRow) => string | null | undefined) {
  return {
    content: (key) => {
      const date = moment(key);
      return (
        typeof date === "string" && (
          <time dateTime={date}>{formatDateTime(new Date(date), getLocale())}</time>
        )
      );
    },
  } satisfies DataTablePreview<SigningKeyRow>;
}

// The expiry's chip: when the key expires, "Never", or the "Expired" badge once it has.
function expiryChip(expiresAt: string | null) {
  if (expiresAt === null) {
    return (
      <Badge variant="property" icon={IconClockOff}>
        {m.signingKeyExpiresNever()}
      </Badge>
    );
  }
  if (isExpired(expiresAt)) {
    return (
      <Badge variant="danger" icon={IconClock}>
        {m.signingKeyExpired()}
      </Badge>
    );
  }
  return momentChip(expiresAt, IconClock);
}

// The columns of the list: a signature icon, the name as the title, and chips for the fingerprint's
// last 16 hex digits, the algorithm, the expiry and when the key was created. The fingerprint's card
// shows it whole. The rows come in the API's order, by creation time; the user may order them by
// name or creation instead. The search finds a key by its name or fingerprint. A field that the API
// leaves out shows no chip.
export function signingKeyColumns(): Array<DataTableColumnDef<SigningKeyRow>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconSignature aria-hidden />,
    },
    {
      id: "name",
      accessorFn: signingKeyName,
      meta: { label: m.signingKeyName, placement: "title" },
      sortFn: (left, right, columnId) =>
        compareNames(String(left.getValue(columnId)), String(right.getValue(columnId))),
    },
    {
      id: "fingerprint",
      accessorKey: "fingerprint",
      meta: { label: m.signingKeyFingerprint, placement: "property" },
      enableSorting: false,
      cell: ({ row }) =>
        row.original.fingerprint !== undefined && (
          <span className={styles.fingerprint}>
            <Badge variant="property" icon={IconFingerprint}>
              {shortFingerprint(row.original.fingerprint)}
            </Badge>
          </span>
        ),
      preview: {
        content: ({ fingerprint }) =>
          fingerprint !== undefined && (
            <span className={styles.fingerprintPreview}>{groupedFingerprint(fingerprint)}</span>
          ),
      },
    },
    {
      id: "algorithm",
      accessorFn: ({ algorithm }) =>
        algorithm === undefined ? undefined : algorithmLabel(algorithm),
      meta: { label: m.signingKeyAlgorithm, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) =>
        row.original.algorithm !== undefined && (
          <Badge variant="property" icon={IconCpu}>
            {algorithmLabel(row.original.algorithm)}
          </Badge>
        ),
    },
    {
      id: "expiresAt",
      accessorFn: ({ expiresAt }) => presentOrNever(expiresAt),
      meta: { label: m.signingKeyExpires, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) => row.original.expiresAt !== undefined && expiryChip(row.original.expiresAt),
      preview: momentPreview((key) => key.expiresAt),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.signingKeyCreatedAt, placement: "property" },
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
