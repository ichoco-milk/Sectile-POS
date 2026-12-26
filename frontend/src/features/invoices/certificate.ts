import { formatDate } from '$shared/dates'
import { i18n } from '$shared/i18n/i18n.svelte'

const DAY_MS = 24 * 60 * 60 * 1000

/** ARCA gives another one at once, but somebody has to ask for it. */
const WARNING_MS = 30 * DAY_MS

/** Says that the certificate of this PC ends soon, or that it did. */
export function certificateWarning(endsAt: string | null): string | undefined {
  if (!endsAt) return undefined
  const left = Date.parse(endsAt) - Date.now()
  if (left < 0) return i18n.t.invoices.certificateEnded
  return left < WARNING_MS ? i18n.t.invoices.certificateEnds(formatDate(endsAt)) : undefined
}
