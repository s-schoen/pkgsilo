import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconCpu from "@tabler/icons-react/icons/IconCpu";
import IconPackage from "@tabler/icons-react/icons/IconPackage";
import IconPackageOff from "@tabler/icons-react/icons/IconPackageOff";
import IconTag from "@tabler/icons-react/icons/IconTag";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";

import styles from "@/features/packages/components/package-columns.module.css";

// The select filters that the Packages tab keeps in the URL, by their columns' ids.
export const PACKAGE_FILTERS = ["publication"] as const;

// The values of the publication filter: ?publication=unpublished keeps the packages that are in no
// distribution.
export const publicationFilters = ["unpublished"] as const;

// The columns of the Packages tab: a package icon, the name as the title with the summary after
// it, and chips for the version, the architecture and when it was uploaded. The search matches the
// name only. The rows keep the API's order (by name, then the newest version first, then by
// architecture), which the table can't compute, since it doesn't know the formats' version
// comparison: no column sorts.
export const packageColumns: Array<DataTableColumnDef<PackageResponse>> = [
  {
    id: "icon",
    meta: { placement: "leading" },
    cell: () => <IconPackage aria-hidden />,
  },
  {
    id: "name",
    accessorKey: "name",
    meta: { label: m.packageName, placement: "title" },
    enableSorting: false,
    cell: ({ row }) => (
      <>
        {row.original.name}
        {row.original.summary !== undefined && row.original.summary !== "" && (
          <span className={styles.summary}>{row.original.summary}</span>
        )}
      </>
    ),
  },
  {
    id: "version",
    accessorKey: "version",
    meta: { label: m.packageVersion, placement: "property" },
    enableGlobalFilter: false,
    enableSorting: false,
    cell: ({ row }) =>
      row.original.version !== undefined && (
        <Badge variant="property" icon={IconTag}>
          {row.original.version}
        </Badge>
      ),
  },
  {
    id: "architecture",
    accessorKey: "architecture",
    meta: { label: m.packageArchitecture, placement: "property" },
    enableGlobalFilter: false,
    enableSorting: false,
    cell: ({ row }) =>
      row.original.architecture !== undefined && (
        <Badge variant="property" icon={IconCpu}>
          {row.original.architecture}
        </Badge>
      ),
  },
  {
    id: "createdAt",
    accessorKey: "createdAt",
    meta: { label: m.packageCreatedAt, placement: "property" },
    enableGlobalFilter: false,
    enableSorting: false,
    cell: ({ row }) =>
      row.original.createdAt !== undefined && (
        <Badge variant="property" icon={IconCalendarPlus}>
          {formatRelativeTime(new Date(row.original.createdAt), getLocale())}
        </Badge>
      ),
    // The chip can't hold RelativeTime's tooltip, since it's a control itself: its card shows the
    // date and the time instead.
    preview: {
      content: ({ createdAt }) =>
        createdAt !== undefined && (
          <time dateTime={createdAt}>{formatDateTime(new Date(createdAt), getLocale())}</time>
        ),
    },
  },
];

// The columns with the filter for unpublished packages, for a repository of whose packages the
// actor may read the distributions of at least one. A package whose distributions are hidden has no
// value, so the filter leaves it out.
export const packageColumnsWithPublication: Array<DataTableColumnDef<PackageResponse>> = [
  ...packageColumns,
  {
    id: "publication",
    accessorFn: ({ distributions }) =>
      distributions === undefined
        ? undefined
        : distributions.length === 0
          ? publicationFilters[0]
          : "published",
    meta: {
      label: m.packageDistributions,
      filterVariant: "select",
      options: [
        { value: publicationFilters[0], label: m.packageUnpublishedFilter, icon: IconPackageOff },
      ],
    },
    enableGlobalFilter: false,
    enableSorting: false,
  },
];
