// Money travels in cents, which are whole numbers. Nothing here calculates with fractions.
import { i18n } from './i18n/i18n.svelte'

// Groups of three digits, or no groups, and up to two decimals. A point and a comma are
// both accepted for either, since the numpad writes one or the other: 1.500 and 1,500
// are one thousand five hundred, and 100.56 and 100,56 are a hundred and some cents.
const NUMBER = /^([1-9]\d{0,2}(?:[.,]\d{3})+|\d+)(?:[.,](\d{1,2}))?$/

/** The limit of any amount: MaxCents in internal/formula/formula.go. */
export const MAX_CENTS = 99_999_999_999

/** Reads what the user wrote. It returns null for nothing, and undefined for no number. */
export function parseCents(text: string): number | null | undefined {
  const trimmed = text.trim()
  if (trimmed === '') return null
  const [, whole, decimals = ''] = NUMBER.exec(trimmed) ?? []
  if (whole === undefined) return undefined
  const value = Number(whole.replace(/[.,]/g, '') + decimals.padEnd(2, '0'))
  return Number.isSafeInteger(value) ? value : undefined
}

/** Writes a value for a field, where separators of thousands would be in the way. */
export const formatForField = (value: number | null) =>
  value === null ? '' : format(value, { useGrouping: false })

export const formatMoney = (cents: number) => `$ ${format(cents)}`

const format = (cents: number, options: Intl.NumberFormatOptions = {}) =>
  new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
    trailingZeroDisplay: 'stripIfInteger',
    useGrouping: 'always',
    ...options,
  }).format(cents / 100)
