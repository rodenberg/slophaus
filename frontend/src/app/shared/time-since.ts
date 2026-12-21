const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const WEEK = 7 * DAY;

/** "now", "12m ago", "3h ago", "4d ago", then the date, in the given language. */
export function timeSince(past: string | Date | number, locale = 'en', now = Date.now()): string {
  const time = new Date(past).getTime();
  const elapsed = Math.max(0, now - time);
  const relative = new Intl.RelativeTimeFormat(locale, {
    style: 'narrow',
    numeric: 'auto',
  });
  if (elapsed < MINUTE) {
    return relative.format(0, 'second');
  }
  if (elapsed < HOUR) {
    return relative.format(-Math.floor(elapsed / MINUTE), 'minute');
  }
  if (elapsed < DAY) {
    return relative.format(-Math.floor(elapsed / HOUR), 'hour');
  }
  if (elapsed < WEEK) {
    return relative.format(-Math.floor(elapsed / DAY), 'day');
  }
  return new Date(time).toLocaleDateString(locale, {
    month: 'short',
    day: 'numeric',
  });
}
