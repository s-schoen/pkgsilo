import IconClock from "@tabler/icons-react/icons/IconClock";
import IconPackages from "@tabler/icons-react/icons/IconPackages";

import { Badge } from "@/components/ui/badge";
import { formatDateTime, formatRelativeTime } from "@/components/ui/relative-time";
import {
  compareNames,
  creatorChip,
  creatorGroup,
  creatorGroupingOption,
  creatorOptions,
  creatorPreview,
} from "@/features/identities/components/identity-columns.tsx";
import { repositoryFormatInfo } from "@/features/repositories/utils/repository-format.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { repositoryFormats } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { DataTableColumnDef, DataTableGroupingOption } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The select filters that the list keeps in the URL, by their columns' ids: ?format=deb and
// ?createdBy=<id>,<id>.
export const REPOSITORY_FILTERS = ["format", "createdBy"] as const;

// The label of a format's value, as the table gives it: the value itself for one it doesn't know,
// and "Unknown format" for the repositories whose format the actor can't read.
function formatLabel(value: unknown): string {
  if (typeof value !== "string") {
    return m.repositoryFormatUnknown();
  }
  const format = repositoryFormats.find((candidate) => candidate === value);
  return format === undefined ? value : repositoryFormatInfo[format].label();
}

// The columns of the list: a repository icon, the name as the title, and chips for the format, the
// creator and the last change. Created only orders the rows. The creator's chip previews the
// creator; the change's previews its date and time. byId resolves the creators; repositories are
// the rows, whose creators the Filters popover offers.
export function repositoryColumns({
  byId,
  repositories,
}: {
  byId: IdentitiesById;
  repositories: ReadonlyArray<RepositoryResponse>;
}): Array<DataTableColumnDef<RepositoryResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconPackages aria-hidden />,
    },
    {
      id: "name",
      accessorFn: repositoryName,
      meta: { label: m.repositoryName, placement: "title" },
      sortFn: (left, right, columnId) =>
        compareNames(String(left.getValue(columnId)), String(right.getValue(columnId))),
    },
    {
      id: "format",
      accessorKey: "format",
      meta: {
        label: m.repositoryFormat,
        placement: "property",
        filterVariant: "select",
        options: repositoryFormats.map((format) => ({
          value: format,
          label: repositoryFormatInfo[format].label,
          icon: repositoryFormatInfo[format].icon,
        })),
      },
      sortUndefined: "last",
      cell: ({ row }) => {
        const { format } = row.original;
        if (format === undefined) {
          return undefined;
        }
        const { label, icon } = repositoryFormatInfo[format];
        return (
          <Badge variant="property" icon={icon}>
            {label()}
          </Badge>
        );
      },
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: {
        label: m.repositoryCreatedBy,
        placement: "property",
        filterVariant: "select",
        options: creatorOptions(repositories, byId),
      },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      getGroupingValue: (repository) => creatorGroup(repository, byId),
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.repositoryCreatedAt },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
    },
    {
      id: "updatedAt",
      accessorKey: "updatedAt",
      meta: { label: m.repositoryUpdatedAt, placement: "property" },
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

// What the Display popover's Group by offers: the format and the creator.
export function repositoryGroupingOptions(byId: IdentitiesById): Array<DataTableGroupingOption> {
  return [
    {
      id: "format",
      label: m.repositoryFormat,
      formatValue: formatLabel,
    },
    creatorGroupingOption(byId),
  ];
}
