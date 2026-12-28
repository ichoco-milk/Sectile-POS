import { PaymentMethodCash, type Sale } from '$contract'

/** What the receipt shows while somebody designs it. */
export const exampleSale = (nameOf: (number: number) => string): Sale => ({
  id: '',
  ticket: 'A-0012',
  soldAt: new Date().toISOString(),
  cancelledAt: null,
  items: [
    { productId: '1', name: nameOf(1), quantity: 1, priceCents: 36_000, isUnlisted: false, barcode: '' },
    { productId: '2', name: nameOf(2), quantity: 5, priceCents: 38_000, isUnlisted: false, barcode: '' },
  ],
  payments: [{ method: PaymentMethodCash, amountCents: 226_000, receivedCents: 300_000, transferId: null }],
})

/** What each of the long example costs, and how many there are. */
const LONG_EXAMPLE = [
  [1, 435_050],
  [2, 389_900],
  [12, 85_000],
  [1, 917_525],
  [6, 420_000],
  [1, 310_000],
  [2, 245_050],
  [12, 178_000],
  [1, 1_289_900],
  [3, 149_000],
  [1, 765_000],
  [4, 20_000],
]

/** Many products, some with a long name, and a total that is rounded: what a design may not be ready for. */
export function longExampleSale(names: string[]): Sale {
  const items = LONG_EXAMPLE.map(([quantity, priceCents], i) => ({
    productId: String(i),
    name: names[i],
    quantity,
    priceCents,
    isUnlisted: false,
    barcode: '',
  }))
  const totalCents = items.reduce((sum, { quantity, priceCents }) => sum + quantity * priceCents, 0)
  const amountCents = totalCents - (totalCents % 1_000)
  const receivedCents = Math.ceil(amountCents / 2_000_000) * 2_000_000
  return {
    id: '',
    ticket: 'A-10482',
    soldAt: new Date().toISOString(),
    cancelledAt: null,
    items,
    payments: [{ method: PaymentMethodCash, amountCents, receivedCents, transferId: null }],
  }
}
