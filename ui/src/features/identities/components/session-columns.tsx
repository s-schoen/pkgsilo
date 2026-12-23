import IconDeviceDesktop from "@tabler/icons-react/icons/IconDeviceDesktop";
import IconHistory from "@tabler/icons-react/icons/IconHistory";
import IconLogin2 from "@tabler/icons-react/icons/IconLogin2";
import IconNetwork from "@tabler/icons-react/icons/IconNetwork";

import { Badge } from "@/components/ui/badge";
import { momentChip, momentPreview } from "@/features/identities/components/moment-chip.tsx";
import { SessionTitle } from "@/features/identities/components/session-title.tsx";
import { m } from "@/paraglide/messages.js";

import type { SessionResponse } from "@/api/gen/client/model/sessionResponse.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";

import styles from "@/features/identities/components/session-columns.module.css";

// The order of the Sessions tab: the last used first.
export const sessionSorting = [{ id: "lastSeenAt", desc: true }];

// A session's name: its user agent as it is, or "Unknown client" where the login sent none or the
// actor can't read it.
function sessionName({ userAgent }: SessionResponse): string {
  return userAgent === undefined || userAgent === "" ? m.sessionUnknownClient() : userAgent;
}

// The columns of the Sessions tab: an icon, the user agent as the title (with a badge on the current
// session's), whose card shows the whole of it, and chips for the IP address, the last use and the
// login. The rows are in sessionSorting's order, which the tab doesn't let the user change. A field
// that the API leaves out, or an unknown IP address, shows no chip. currentId is the id of the
// session that the UI uses.
export function sessionColumns(
  currentId: string | undefined,
): Array<DataTableColumnDef<SessionResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconDeviceDesktop aria-hidden />,
    },
    {
      id: "userAgent",
      accessorFn: sessionName,
      meta: { label: m.sessionUserAgent, placement: "title" },
      enableSorting: false,
      cell: ({ row }) => (
        <SessionTitle name={sessionName(row.original)} isCurrent={row.original.id === currentId} />
      ),
      preview: {
        content: ({ userAgent }) =>
          userAgent !== undefined &&
          userAgent !== "" && <span className={styles.userAgent}>{userAgent}</span>,
      },
    },
    {
      id: "clientIp",
      accessorKey: "clientIp",
      meta: { label: m.sessionClientIp, placement: "property" },
      enableSorting: false,
      cell: ({ row }) =>
        typeof row.original.clientIp === "string" && (
          <Badge variant="property" icon={IconNetwork}>
            {row.original.clientIp}
          </Badge>
        ),
    },
    {
      id: "lastSeenAt",
      accessorKey: "lastSeenAt",
      meta: { label: m.sessionLastSeenAt, placement: "property" },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
      cell: ({ row }) =>
        row.original.lastSeenAt !== undefined && momentChip(row.original.lastSeenAt, IconHistory),
      preview: momentPreview((session) => session.lastSeenAt),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.sessionCreatedAt, placement: "property" },
      enableGlobalFilter: false,
      enableSorting: false,
      cell: ({ row }) =>
        row.original.createdAt !== undefined && momentChip(row.original.createdAt, IconLogin2),
      preview: momentPreview((session) => session.createdAt),
    },
  ];
}
