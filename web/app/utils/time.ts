const millisecondsPerMinute = 60_000
const minutePrecision = 'YYYY-MM-DDTHH:MM'.length

/**
 * Converts an RFC 3339 time to what `<input type="datetime-local">` shows: minutes, in
 * the browser's time zone. Text that isn't a time gives an empty input.
 */
export function toDateTimeInput(time: string): string {
  const date = new Date(time)
  if (Number.isNaN(date.getTime())) return ''
  const shiftedToLocal = new Date(date.getTime() - date.getTimezoneOffset() * millisecondsPerMinute)
  return shiftedToLocal.toISOString().slice(0, minutePrecision)
}

/** Converts the value of `<input type="datetime-local">` to an RFC 3339 time in UTC. */
export function fromDateTimeInput(value: string): string {
  return value === '' ? '' : new Date(value).toISOString()
}

const localTimeFormat = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeStyle: 'medium' })

/** The time zone of every time that the dashboard shows, such as "Asia/Jakarta". */
export const localTimeZone = localTimeFormat.resolvedOptions().timeZone

/** Shows an RFC 3339 time in the browser's time zone, such as "2 Jan 2026, 10:04:05". */
export function formatLocalTime(time: string): string {
  return localTimeFormat.format(new Date(time))
}

/** Shows how long something took, such as "85 ms" or "12.3 s". */
export function formatDuration(milliseconds: number): string {
  return milliseconds < 1000 ? `${milliseconds} ms` : `${(milliseconds / 1000).toFixed(1)} s`
}
