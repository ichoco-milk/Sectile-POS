/** The maximum of internal/products/quantity.go. */
const MAX = 1_000_000_000

export type QuantityError = 'required' | 'invalid' | 'fraction' | 'negative' | 'tooLarge'

/**
 * What the stock of a product starts with when more units were sold than there were. It is not
 * the `-` of the keyboard, which takes units out.
 */
const MINUS = '−'

const NUMBER = /^\s*(−?\d+)/
const PATTERN = /^(−?\d+)?([-+*/]\d+)*$/

/** Writes a quantity so that it is read as a number, and not as an operation. */
export const writeQuantity = (quantity: number) => String(quantity).replace('-', MINUS)

/** Returns the number that a text starts with, or undefined if it starts with an operation. */
function firstNumber(text: string): number | undefined {
  const written = NUMBER.exec(text)?.[1]
  return written === undefined ? undefined : Number(written.replace(MINUS, '-'))
}

/**
 * Calculates what is written in a quantity, such as `8` or `5+1+1`, from left to right.
 * If it starts with an operation, such as `+1`, it applies to the current quantity.
 * Those operations can end as low as the lowest, and a count cannot be below 0.
 */
export function calculateQuantity(text: string, current: number, lowest: number): number | QuantityError {
  const compact = text.replace(/\s/g, '')
  if (!compact) return 'required'
  if (!PATTERN.test(compact)) return 'invalid'
  let result = firstNumber(compact) ?? current
  for (const [, operator, digits] of compact.matchAll(/([-+*/])(\d+)/g)) {
    const operand = Number(digits)
    if (operator === '+') result += operand
    else if (operator === '-') result -= operand
    else if (operator === '*') result *= operand
    else result /= operand
  }
  if (!Number.isInteger(result)) return 'fraction'
  if (result < (saysHowMany(compact, current) ? 0 : lowest)) return 'negative'
  return result > MAX ? 'tooLarge' : result
}

/**
 * Whether a text says how many units there are, instead of how many to add or take out. The
 * number that the field already had says nothing: `5+1` from 5 is the same as `+1`.
 */
export function saysHowMany(text: string, current: number): boolean {
  const first = firstNumber(text)
  return first !== undefined && first !== current
}
