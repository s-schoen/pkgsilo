import IconClock from "@tabler/icons-react/icons/IconClock";
import IconShieldLock from "@tabler/icons-react/icons/IconShieldLock";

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
import { policyName } from "@/features/policies/utils/policy-name.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { DataTableColumnDef, DataTableGroupingOption } from "@/components/ui/data-table";
import type { IdentitiesById } from "@/features/identities/components/identity-columns.tsx";

// The select filters that the list keeps in the URL, by their columns' ids: ?createdBy=<id>,<id>.
export const POLICY_FILTERS = ["createdBy"] as const;

// The columns of the list: a policy icon, the name as the title, and chips for the creator and the
// last change. Created only orders the rows. The creator's chip previews the creator; the change's
// previews its date and time. byId resolves the creators; policies are the rows, whose creators the
// Filters popover offers.
export function policyColumns({
  byId,
  policies,
}: {
  byId: IdentitiesById;
  policies: ReadonlyArray<PolicyResponse>;
}): Array<DataTableColumnDef<PolicyResponse>> {
  return [
    {
      id: "icon",
      meta: { placement: "leading" },
      cell: () => <IconShieldLock aria-hidden />,
    },
    {
      id: "name",
      accessorFn: policyName,
      meta: { label: m.policyName, placement: "title" },
      sortFn: (left, right, columnId) =>
        compareNames(String(left.getValue(columnId)), String(right.getValue(columnId))),
    },
    {
      id: "createdBy",
      accessorKey: "createdBy",
      meta: {
        label: m.policyCreatedBy,
        placement: "property",
        filterVariant: "select",
        options: creatorOptions(policies, byId),
      },
      // The value is an id, which neither the search nor the order makes sense of.
      enableGlobalFilter: false,
      enableSorting: false,
      getGroupingValue: (policy) => creatorGroup(policy, byId),
      cell: ({ row }) => creatorChip(row.original.createdBy, byId),
      preview: creatorPreview(byId),
    },
    {
      id: "createdAt",
      accessorKey: "createdAt",
      meta: { label: m.policyCreatedAt },
      enableGlobalFilter: false,
      sortFn: "datetime",
      sortUndefined: "last",
    },
    {
      id: "updatedAt",
      accessorKey: "updatedAt",
      meta: { label: m.policyUpdatedAt, placement: "property" },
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
export function policyGroupingOptions(byId: IdentitiesById): Array<DataTableGroupingOption> {
  return [creatorGroupingOption(byId)];
}
