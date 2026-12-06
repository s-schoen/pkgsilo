import { constructSortFn } from "@tanstack/react-table";

// A time as the number that orders it: a Date, or a string as the API sends one (RFC 3339). Any
// other value stays as it is.
function toTime(value: unknown): unknown {
  if (value instanceof Date) {
    return value.getTime();
  }
  return typeof value === "string" ? Date.parse(value) : value;
}

// Sorts by time, for a column of Dates or of the API's times, which names it with
// sortFn: "datetime". TanStack's own compares only Dates as times. The text and alphanumeric
// sorts get the API's times wrong, since the API leaves out a fraction of a second that is zero
// and the trailing zeros of the others: as text, 10:00:00Z comes after 10:00:00.5Z, and the
// alphanumeric sort takes .5 for less than .25.
export const sortFn_datetime = constructSortFn({
  resolveDataValue: toTime,
  sort: (left, right) => (left === right ? 0 : left > right ? 1 : -1),
});
