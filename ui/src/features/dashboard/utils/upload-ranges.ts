import type { PackageOverviewResponseUploadsItem } from "@/api/gen/client/model/packageOverviewResponseUploadsItem.ts";

const days = 30;
const months = 12;

// The uploads of a day or a month.
export type UploadCount = {
  // The start of the day or the month, at midnight UTC.
  start: Date;
  // The number of packages, 0 if there were no uploads.
  packages: number;
};

// The UTC day of a time, as YYYY-MM-DD, as the package overview names its days.
export function utcDay(time: Date): string {
  return time.toISOString().slice(0, 10);
}

// The uploads of each of the 30 days until today, a day as YYYY-MM-DD, oldest first.
export function uploadsByDay(
  uploads: ReadonlyArray<PackageOverviewResponseUploadsItem>,
  today: string,
): Array<UploadCount> {
  const counts = new Map(uploads.map(({ date, packages }) => [date, packages]));
  const last = new Date(today);

  return Array.from({ length: days }, (_, index) => {
    const start = new Date(last);
    start.setUTCDate(last.getUTCDate() - (days - 1 - index));
    return { start, packages: counts.get(utcDay(start)) ?? 0 };
  });
}

// The uploads of each of the 12 months until the one of today, a day as YYYY-MM-DD, oldest first.
export function uploadsByMonth(
  uploads: ReadonlyArray<PackageOverviewResponseUploadsItem>,
  today: string,
): Array<UploadCount> {
  const counts = new Map<string, number>();
  for (const { date, packages } of uploads) {
    const month = monthOf(date);
    counts.set(month, (counts.get(month) ?? 0) + packages);
  }
  const last = new Date(today);

  return Array.from({ length: months }, (_, index) => {
    const start = new Date(
      Date.UTC(last.getUTCFullYear(), last.getUTCMonth() - (months - 1 - index), 1),
    );
    return { start, packages: counts.get(monthOf(utcDay(start))) ?? 0 };
  });
}

// The month of a day, as YYYY-MM.
function monthOf(day: string): string {
  return day.slice(0, 7);
}
