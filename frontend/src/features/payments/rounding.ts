/**
 * Returns what to charge in cash: the total, down to the last multiple of the step. What is
 * below the first one stays as it is, or it would be free.
 */
export const roundCash = (totalCents: number, stepCents: number) =>
  totalCents < stepCents ? totalCents : totalCents - (totalCents % stepCents)
