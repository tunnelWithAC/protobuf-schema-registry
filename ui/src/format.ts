const dateFormat = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
})

const dateTimeFormat = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'UTC',
})

/** Formats an RFC 3339 timestamp as e.g. "11 Dec 2026" (UTC, so it matches the registry). */
export function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : dateFormat.format(d)
}

/** Formats an RFC 3339 timestamp as e.g. "11 Dec 2026, 21:12 UTC" (suffix optional). */
export function formatDateTime(iso: string, { utcSuffix = true } = {}): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return utcSuffix ? `${dateTimeFormat.format(d)} UTC` : dateTimeFormat.format(d)
}

/** Formats a byte count as e.g. "298 B", "4.2 KB", "1.5 MB" (1 KB = 1024 B). */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`
}

/** Shortens a hex digest to its first and last 8 characters. */
export function shortHash(hash: string): string {
  return hash.length > 20 ? `${hash.slice(0, 8)}…${hash.slice(-8)}` : hash
}
