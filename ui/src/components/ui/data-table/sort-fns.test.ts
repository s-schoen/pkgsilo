import { useTable } from "@tanstack/react-table";
import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { dataTableFeatures } from "@/components/ui/data-table/types.ts";

import type { DataTableColumnDef } from "@/components/ui/data-table/types.ts";

type Item = { id: string; at: string | Date | undefined };

const columns: Array<DataTableColumnDef<Item>> = [
  { accessorKey: "at", sortFn: "datetime", sortUndefined: "last" },
];

// The ids of the items, sorted by their time.
function sortedIds(items: Array<Item>, desc = false) {
  const { result } = renderHook(() =>
    useTable({
      features: dataTableFeatures,
      columns,
      data: items,
      getRowId: (item) => item.id,
      initialState: { sorting: [{ id: "at", desc }] },
    }),
  );
  return result.current.getRowModel().rows.map((row) => row.id);
}

describe("the datetime sort", () => {
  // The API's times in one second, with as many digits of the fraction as it sends.
  const items: Array<Item> = [
    { id: "half", at: "2026-12-06T10:00:00.5Z" },
    { id: "none", at: undefined },
    { id: "quarter", at: "2026-12-06T10:00:00.25Z" },
    { id: "whole", at: "2026-12-06T10:00:00Z" },
    { id: "before", at: "2026-12-06T09:59:59.999999Z" },
  ];

  it("sorts the API's times as times", () => {
    expect(sortedIds(items)).toEqual(["before", "whole", "quarter", "half", "none"]);
  });

  it("sorts them newest first, still without a time last", () => {
    expect(sortedIds(items, true)).toEqual(["half", "quarter", "whole", "before", "none"]);
  });

  it("sorts Dates", () => {
    expect(
      sortedIds([
        { id: "later", at: new Date("2026-12-06T10:00:01Z") },
        { id: "earlier", at: new Date("2026-12-06T10:00:00Z") },
      ]),
    ).toEqual(["earlier", "later"]);
  });
});
