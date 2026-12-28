import type { PendingProduct } from '$contract'
import { getPendingProducts, searchable } from '$features/inventory'
import { cart } from './cart.svelte'

type Known = Pick<PendingProduct, 'id' | 'name' | 'priceCents' | 'barcode'>

/** Returns what was sold before without being in the inventory, starting with this sale. */
export async function listKnown(): Promise<Known[]> {
  const inCart = cart.items.flatMap(({ productId, name, priceCents, unlisted }) =>
    unlisted ? [{ id: productId, name, priceCents, barcode: unlisted.barcode }] : [],
  )
  // Without the answer it is another one, which the user can also add.
  return [...inCart, ...(await getPendingProducts().catch(() => []))]
}

/** Finds the same thing, so that the user adds it to the inventory only once. */
export const findSame = (list: Known[], name: string, barcode: string) =>
  list.find((known) =>
    known.barcode && barcode ? known.barcode === barcode : searchable(known.name.trim()) === searchable(name.trim()),
  )
