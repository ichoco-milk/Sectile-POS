import { i18n } from './i18n/i18n.svelte'

const format = (date: Date, options: Intl.DateTimeFormatOptions) =>
  new Intl.DateTimeFormat(i18n.language, options).format(date)

/** Writes a moment, as in "25 dic 2026, 18:37". */
export const formatMoment = (time: string) => format(new Date(time), { dateStyle: 'medium', timeStyle: 'short' })

/** Writes the date of a moment, as in "25 dic 2026". */
export const formatDate = (time: string) => format(new Date(time), { dateStyle: 'medium' })

/** Writes the time of a moment, as in "18:37". */
export const formatTime = (time: string) => format(new Date(time), { timeStyle: 'short' })

/** Writes a date such as "2026-12-25", as in "viernes, 25 de diciembre de 2026". */
export const formatDay = (day: string) => format(new Date(`${day}T12:00`), { dateStyle: 'full' })

/** Writes a date such as "2026-12-25" as in "25/12/2026". */
export const formatShortDay = (day: string) =>
  format(new Date(`${day}T12:00`), { day: '2-digit', month: '2-digit', year: 'numeric' })

/** Writes a moment as in "25/12/2026 18:37". */
export const formatShortMoment = (time: string) =>
  `${format(new Date(time), { day: '2-digit', month: '2-digit', year: 'numeric' })} ${formatTime(time)}`

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['day', 24 * 60 * 60 * 1000],
  ['hour', 60 * 60 * 1000],
  ['minute', 60 * 1000],
]

/** Writes how long ago a moment was, as in "hace 3 h". */
export function formatAgo(time: string): string {
  const elapsed = Date.now() - Date.parse(time)
  const largest = UNITS.find(([, length]) => elapsed >= length)
  if (!largest) return i18n.t.common.justNow
  const [unit, length] = largest
  return new Intl.RelativeTimeFormat(i18n.language, { style: 'short' }).format(-Math.floor(elapsed / length), unit)
}

/** Returns the date of some days ago, as in "2026-12-25", by the clock of this PC. */
export function dayBefore(days: number): string {
  const now = new Date()
  const date = new Date(now.getFullYear(), now.getMonth(), now.getDate() - days)
  const twoDigits = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${twoDigits(date.getMonth() + 1)}-${twoDigits(date.getDate())}`
}
