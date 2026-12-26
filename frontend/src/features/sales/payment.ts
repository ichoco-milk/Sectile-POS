import type { Payment, SaleInput } from '$contract'

/** What the customer paid for a sale. In cash it may be a bit less than its total. */
export const paidOf = ({ payments }: SaleInput) => payments.reduce((paid, { amountCents }) => paid + amountCents, 0)

/** What its products add up to. */
export const totalOf = ({ items }: SaleInput) =>
  items.reduce((total, { quantity, priceCents }) => total + quantity * priceCents, 0)

const received = ({ receivedCents }: Payment) => receivedCents !== null

/** What was given back in cash, or undefined if nobody wrote what the customer handed over. */
export const changeOf = ({ payments }: SaleInput) =>
  payments.some(received)
    ? payments.reduce((change, { amountCents, receivedCents }) => change + (receivedCents ?? amountCents) - amountCents, 0)
    : undefined
