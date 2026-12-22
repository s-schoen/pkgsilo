const minute = 60;
const hour = 60 * minute;
const day = 24 * hour;

// The mean lengths of a month and a year of the Gregorian calendar, in days.
const daysPerMonth = 365.2425 / 12;
const daysPerYear = 365.2425;

// How long ago, or in how long, date is from now, as the locale says it: "now", "3 hours ago",
// "yesterday", "in 3 months".
//
// Below a day, it's the whole minutes or hours. From a day on, it's the days of the calendar in the
// local time zone, so that "yesterday" and "tomorrow" (and German's "vorgestern" and "übermorgen")
// name the day that they mean; from a week on, the nearest number of weeks, months or years, always
// as a number, since "last month" or "next year" would name another one than the date's.
export function formatRelativeTime(date: Date, locale: string, now: Date = new Date()): string {
  const calendar = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const seconds = (date.getTime() - now.getTime()) / 1000;
  const distance = Math.abs(seconds);
  if (distance < minute) {
    return calendar.format(0, "second");
  }
  if (distance < hour) {
    return calendar.format(Math.trunc(seconds / minute), "minute");
  }
  const days = calendarDay(date) - calendarDay(now);
  // A day of 25 hours, as when summer time ends, may hold both.
  if (distance < day || days === 0) {
    return calendar.format(Math.trunc(seconds / hour), "hour");
  }
  if (Math.abs(days) < 7) {
    return calendar.format(days, "day");
  }

  const numeric = new Intl.RelativeTimeFormat(locale, { numeric: "always" });
  if (Math.abs(days) < 30) {
    return numeric.format(Math.round(days / 7), "week");
  }
  const months = Math.round(days / daysPerMonth);
  if (Math.abs(months) < 12) {
    return numeric.format(months, "month");
  }
  return numeric.format(Math.round(days / daysPerYear), "year");
}

// The number of the date's day in the local time zone, which counts up by one each day.
function calendarDay(date: Date): number {
  return Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / (day * 1000);
}

// The date and the time, as the locale writes them: "Nov 22, 2026, 3:04 PM".
export function formatDateTime(date: Date, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }).format(date);
}
