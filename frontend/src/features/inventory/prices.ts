import type { Offer } from '$contract'

export type StoreOffer = Offer & { store: string }

/** A product, with what each store asks for it. */
export type PricedProduct = {
  barcode: string
  name: string
  offers: StoreOffer[]
  /** The price that the app would put, in cents. */
  suggestedCents: number
}

const ROUND_TO_CENTS = 1_000

/** Joins what the stores sell by its barcode. First go the products that more of them have, and then in their order. */
export function groupOffers(offers: StoreOffer[]): PricedProduct[] {
  const groups = Map.groupBy(offers, ({ barcode }) => barcode)
  return [...groups]
    .map(([barcode, all]) => {
      // A store may have the same product twice.
      const own = all.filter(({ store }, index) => all.findIndex((other) => other.store === store) === index)
      return { barcode, name: own[0].name, offers: own, suggestedCents: suggest(own.map(({ priceCents }) => priceCents)) }
    })
    .sort((a, b) => b.offers.length - a.offers.length)
}

/** The one in the middle, which a sale or a mistake of one store does not move, rounded to $ 10. */
export function suggest(prices: number[]): number {
  const sorted = prices.toSorted((a, b) => a - b)
  const half = sorted.length / 2
  const middle = (sorted[Math.ceil(half) - 1] + sorted[Math.floor(half)]) / 2
  return Math.round(middle / ROUND_TO_CENTS) * ROUND_TO_CENTS || Math.round(middle)
}
