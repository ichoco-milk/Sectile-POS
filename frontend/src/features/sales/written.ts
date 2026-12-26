/**
 * Reads what is written to add a product, as in `3*yerba`: how many units, and of what. Without
 * a `*`, it does not say how many.
 */
export function readWritten(text: string): { quantity?: number; search: string } {
  const [, digits, rest] = /^\s*(\d{1,6})\s*\*(.*)$/.exec(text) ?? []
  return digits === undefined ? { search: text.trim() } : { quantity: Number(digits), search: rest.trim() }
}
