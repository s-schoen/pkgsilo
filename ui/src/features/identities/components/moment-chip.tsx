import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { getLocale } from "@/paraglide/runtime.js";

import type { DataTablePreview } from "@/components/ui/data-table";
import type { TablerIcon } from "@tabler/icons-react";
import type { RowData } from "@tanstack/react-table";

// A chip of a moment, relative to now, for the lists of an identity's page. The chip can't hold
// RelativeTime's tooltip, since it's a control itself: its card shows the date and the time instead
// (momentPreview).
export function momentChip(date: string, icon: TablerIcon) {
  return (
    <Badge variant="property" icon={icon}>
      {formatRelativeTime(new Date(date), getLocale())}
    </Badge>
  );
}

// The card of a moment's chip: its date and time; none without one.
export function momentPreview<TData extends RowData>(
  moment: (row: TData) => string | null | undefined,
): DataTablePreview<TData> {
  return {
    content: (row) => {
      const date = moment(row);
      return (
        typeof date === "string" && (
          <time dateTime={date}>{formatDateTime(new Date(date), getLocale())}</time>
        )
      );
    },
  };
}
