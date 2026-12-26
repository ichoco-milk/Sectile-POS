import type { Product } from '$contract'
import { cart } from './cart.svelte'

/** What the user has to say before something can be added to the sale. */
export type Question =
  | { kind: 'price'; product: Product; quantity: number }
  | { kind: 'unknown'; barcode: string; quantity: number }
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
