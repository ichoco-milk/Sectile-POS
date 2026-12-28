import type { Product } from '$contract'
import { cart } from './cart.svelte'

/** What the user has to say before something can be added to the sale. */
export type Question =
  | { kind: 'price'; product: Product; quantity: number }
  | { kind: 'unknown'; barcode: string; quantity: number }
  /** What is not in the inventory, to sell it anyway. The barcode is empty if it was not scanned. */
  | { kind: 'unlisted'; name: string; barcode: string; quantity: number }
  /** Two PCs gave the same barcode to different products, without knowing. */
  | { kind: 'repeated'; barcode: string; products: Product[]; quantity: number }

const list = $state<Question[]>([])

/**
 * Those that wait for an answer, because the user may go on scanning meanwhile. They stay if the
 * user leaves the screen, as to add the product that was missing.
 */
export const questions = {
  get current(): Question | undefined {
    return list[0]
  },
  /** The same product is asked for once, with all its units. */
  add(question: Question) {
    const same = list.find((other) => productOf(other) === productOf(question))
    if (same) same.quantity += question.quantity
    else list.push(question)
  },
  /** Asks about the current one in another way. */
  replace(question: Question) {
    list[0] = question
  },
  /** Changes how many units the current one is about. What is scanned later is added to them. */
  setQuantity(quantity: number) {
    if (list[0]) list[0].quantity = quantity
  },
  /** Goes on to the next one. */
  next() {
    list.shift()
  },
}

const productOf = (question: Question) => (question.kind === 'price' ? question.product.id : question.barcode)

/** Adds units of a product to the sale, once the user has said its price if it has none. */
export function addToCart(product: Product, quantity: number) {
  if (product.priceCents) cart.add(product, product.priceCents, quantity)
  else questions.add({ kind: 'price', product, quantity })
}
