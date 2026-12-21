/** Short forms used across the views. */

export function shortHash(hash: string | undefined): string {
  return (hash ?? '').slice(0, 7);
}

/** "Today 10:42", "Yesterday 17:30", "16 Dec 15:21", or a date with year. */
export function commitDate(seconds: number, now = new Date()): string {
  if (!seconds) {
    return '';
  }
  const date = new Date(seconds * 1000);
  const time = date.toLocaleTimeString(undefined, {
    hour: '2-digit',
    minute: '2-digit',
  });
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const day = 86_400_000;
  if (date.getTime() >= startOfToday) {
    return `Today ${time}`;
  }
  if (date.getTime() >= startOfToday - day) {
    return `Yesterday ${time}`;
  }
  if (date.getFullYear() === now.getFullYear()) {
    return `${date.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })} ${time}`;
  }
  return date.toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  });
}

/** "20 December 2026 at 10:42". */
export function longDate(seconds: number): string {
  if (!seconds) {
    return '';
  }
  return new Date(seconds * 1000).toLocaleString(undefined, {
    dateStyle: 'long',
    timeStyle: 'short',
  });
}

/** "3 hours ago". */
export function ago(seconds: number, now = Date.now()): string {
  if (!seconds) {
    return 'never';
  }
  const elapsed = Math.max(0, now / 1000 - seconds);
  const format = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  if (elapsed < 60) return format.format(0, 'second');
  if (elapsed < 3600) return format.format(-Math.floor(elapsed / 60), 'minute');
  if (elapsed < 86400) return format.format(-Math.floor(elapsed / 3600), 'hour');
  if (elapsed < 86400 * 30) return format.format(-Math.floor(elapsed / 86400), 'day');
  if (elapsed < 86400 * 365) return format.format(-Math.floor(elapsed / (86400 * 30)), 'month');
  return format.format(-Math.floor(elapsed / (86400 * 365)), 'year');
}

/** "2 h", "3 d": an age in one short unit. */
export function shortAge(seconds: number, now = Date.now()): string {
  const elapsed = Math.max(0, now / 1000 - seconds);
  if (elapsed < 3600) return `${Math.max(1, Math.floor(elapsed / 60))} m`;
  if (elapsed < 86400) return `${Math.floor(elapsed / 3600)} h`;
  if (elapsed < 86400 * 365) return `${Math.floor(elapsed / 86400)} d`;
  return `${Math.floor(elapsed / (86400 * 365))} y`;
}

export function fileName(path: string): string {
  const index = path.lastIndexOf('/');
  return index < 0 ? path : path.slice(index + 1);
}

export function folderName(path: string): string {
  const index = path.lastIndexOf('/');
  return index < 0 ? '' : path.slice(0, index);
}

export function byteSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
