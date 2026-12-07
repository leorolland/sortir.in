export enum DateRange {
  TODAY = "today",
  TOMORROW = "tomorrow",
  THIS_WEEK = "this_week",
  TWO_WEEKS = "two_weeks",
}

export type DateWindow = {
  min: Date;
  max: Date;
};

function dayAt3am(from: Date, dayOffset: number): Date {
  const date = new Date(from);
  date.setDate(date.getDate() + dayOffset);
  date.setHours(3, 0, 0, 0);
  return date;
}

/**
 * Returns the [min, max] window during which events are displayed for the
 * given range. An event is part of the range when its [begin, end] interval
 * overlaps the window: `begin <= max && end >= min`. This keeps ongoing
 * events visible and includes night activities ending up to 3am the next day.
 */
export function getDateWindow(range: DateRange): DateWindow {
  const now = new Date();
  const min = new Date(now);

  switch (range) {
    case DateRange.TODAY: {
      // From now until 3am tomorrow (night activities included)
      return { min, max: dayAt3am(now, 1) };
    }
    case DateRange.TOMORROW: {
      // Tomorrow's day and its night, from 3am to 3am
      return getDateWindowForDay(dayAt3am(now, 1));
    }
    case DateRange.THIS_WEEK: {
      // Until Monday 3am: the next Sunday's night belongs to the week
      const daysToSunday = 7 - now.getDay();
      return { min, max: dayAt3am(now, daysToSunday + 1) };
    }
    case DateRange.TWO_WEEKS: {
      // The Go deep links' browse window: everything reachable within two
      // weeks, far events falling back to the `date` day view instead
      return { min, max: dayAt3am(now, 14) };
    }
  }
}

/**
 * Window for one specific calendar day: [3am that day, 3am the next day],
 * the same semantics as TOMORROW — night activities belong to the day that
 * started them.
 */
export function getDateWindowForDay(day: Date): DateWindow {
  return { min: dayAt3am(day, 0), max: dayAt3am(day, 1) };
}

/**
 * Local date as "YYYY-MM-DD", the format carried by the map URL `date`
 * parameter (specific-day view).
 */
export function toDayString(day: Date): string {
  const year = day.getFullYear();
  const month = (day.getMonth() + 1).toString().padStart(2, "0");
  const dayOfMonth = day.getDate().toString().padStart(2, "0");
  return `${year}-${month}-${dayOfMonth}`;
}

/**
 * Inverse of toDayString: local date at midnight, or null for malformed or
 * impossible values ("2026-02-30" rolls over and is rejected).
 */
export function parseDayString(value: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) return null;

  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const date = new Date(year, month - 1, day);
  if (
    date.getFullYear() !== year ||
    date.getMonth() !== month - 1 ||
    date.getDate() !== day
  ) {
    return null;
  }
  return date;
}

/**
 * Label for the TODAY range: the day reads as "Ce soir" from late afternoon
 * until the 3am window edge, matching the map's date selector.
 */
export function getTodayRangeLabel(): string {
  const hour = new Date().getHours();
  return hour >= 16 || hour < 4 ? "Ce soir" : "Aujourd'hui";
}

/**
 * Formats a date the same way PocketBase stores dates
 * ("2006-01-02 15:04:05.000Z") so that filter comparisons are exact.
 */
export function formatDateForFilter(date: Date): string {
  return date.toISOString().replace("T", " ");
}

/**
 * Format a time as HH:MM in French format (with 'h' separator)
 */
function formatTimeHourMinute(date: Date): string {
  const hours = date.getHours().toString().padStart(2, "0");
  const minutes = date.getMinutes().toString().padStart(2, "0");
  return `${hours}h${minutes}`;
}

/**
 * Check if a date is tomorrow
 */
function isTomorrow(date: Date): boolean {
  const now = new Date();
  const tomorrow = new Date(now);
  tomorrow.setDate(tomorrow.getDate() + 1);

  return (
    date.getDate() === tomorrow.getDate() &&
    date.getMonth() === tomorrow.getMonth() &&
    date.getFullYear() === tomorrow.getFullYear()
  );
}

function isToday(date: Date): boolean {
  const now = new Date();
  return (
    date.getDate() === now.getDate() &&
    date.getMonth() === now.getMonth() &&
    date.getFullYear() === now.getFullYear()
  );
}

function formatTimeRange(beginDate: Date, endDate: Date | null): string {
  const startTime = formatTimeHourMinute(beginDate);

  if (!endDate) {
    return startTime;
  }

  const endTime = formatTimeHourMinute(endDate);
  return `${startTime} → ${endTime}`;
}

/**
 * Returns a formatted time display string for events
 * For status: "En cours", "Terminé", or "À venir"
 * For display: "14h30 → 16h00" or "Demain 14h30 → 16h00"
 */
export function getRelativeTimeDisplay(
  beginDateString: string,
  endDateString?: string
): {
  status: string;
  display: string;
} {
  const now = new Date();
  const beginDate = new Date(beginDateString);
  const endDate = endDateString ? new Date(endDateString) : null;

  let timeDisplay = formatTimeRange(beginDate, endDate);

  if (isTomorrow(beginDate)) {
    timeDisplay = `Demain ${timeDisplay}`;
  } else if (!isToday(beginDate)) {
    const dayNames = [
      "Dimanche",
      "Lundi",
      "Mardi",
      "Mercredi",
      "Jeudi",
      "Vendredi",
      "Samedi",
    ];
    const dayOfWeek = dayNames[beginDate.getDay()];
    timeDisplay = `${dayOfWeek} ${timeDisplay}`;
  }

  let status: string;

  if (now >= beginDate && endDate && now <= endDate) {
    status = "En cours";
  } else if (now > beginDate && (!endDate || now > endDate)) {
    status = "Terminé";
  } else {
    status = "À venir";
  }

  return {
    status,
    display: timeDisplay,
  };
}
