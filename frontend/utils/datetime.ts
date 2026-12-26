export interface DateStyle {
  timezone: string
  date_format: string
  time_format: string
}

// Due dates and the like are calendar days, sent as a bare date or as UTC midnight. Shifting
// them into a zone west of UTC would print the day before.
const CALENDAR_DAY = /^\d{4}-\d{2}-\d{2}(T00:00:00(\.0+)?Z)?$/

function parts(date: Date, timeZone: string, options: Intl.DateTimeFormatOptions): Record<string, string> {
  const formatter = new Intl.DateTimeFormat('en-GB', { ...options, timeZone })
  return Object.fromEntries(formatter.formatToParts(date).map(p => [p.type, p.value]))
}

export function formatDateIn(value: string | Date | null | undefined, style: DateStyle): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  const zone = typeof value === 'string' && CALENDAR_DAY.test(value) ? 'UTC' : style.timezone
  const month = style.date_format === 'DD MMM YYYY' ? 'short' : '2-digit'
  const p = parts(date, zone, { day: '2-digit', month, year: 'numeric' })
  return style.date_format
    .replace('YYYY', p.year!)
    .replace('MMM', p.month!)
    .replace('MM', p.month!)
    .replace('DD', p.day!)
}

export function formatDateTimeIn(value: string | Date | null | undefined, style: DateStyle): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  const time = new Intl.DateTimeFormat('en-US', {
    timeZone: style.timezone,
    hour: '2-digit',
    minute: '2-digit',
    hour12: style.time_format !== '24h',
    hourCycle: style.time_format === '24h' ? 'h23' : undefined,
  }).format(date)
  return `${formatDateIn(date, style)} ${time}`
}
