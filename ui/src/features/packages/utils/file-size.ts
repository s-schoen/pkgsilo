// The units of formatFileSize, each 1000 times the one before, as Intl.NumberFormat names them.
const units = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"] as const;

// A file's size in bytes for the user, in the largest unit that keeps it at 1 or more, with at most
// one decimal and in the locale's words: 1536 is "1.5 kB", 87 is "87 byte" ("87 Byte" in German).
export function formatFileSize(bytes: number, locale: string): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit += 1;
  }
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: units[unit],
    unitDisplay: "short",
    maximumFractionDigits: unit === 0 ? 0 : 1,
  }).format(value);
}
