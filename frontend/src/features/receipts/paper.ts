/** Those that almost every printer of receipts uses. */
export const COMMON_WIDTHS = [58, 80]

const MIN_WIDTH = 40
const MAX_WIDTH = 120

/** Returns the width of a paper that somebody wrote, in millimeters, or undefined if it cannot be. The limits are those of internal/receipts. */
export function parseWidth(text: string): number | undefined {
  const width = /^\s*\d{1,3}\s*$/.test(text) ? Number(text) : 0
  return width >= MIN_WIDTH && width <= MAX_WIDTH ? width : undefined
}
