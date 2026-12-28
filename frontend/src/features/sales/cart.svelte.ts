import type { Product } from '$contract'
import { getProduct } from '$features/inventory'

const STORAGE_KEY = 'pos.cart'

/** The maximum of internal/sales/save.go. */
export const MAX_QUANTITY = 100_000

export type CartItem = {
  productId: string
  name: string
  quantity: number
  /** What each unit costs to the customer. */
  priceCents: number
  /** Whether the user said the price, because the product has none. */
  isPriceAsked: boolean
  /** What it cost when it was added, if the product has another price since then. */
  previousCents?: number
  /** Only in what is not in the inventory. Its barcode is empty if nobody scanned it. */
  unlisted?: { barcode: string }
}

type Unfinished = {
  /** The ID that the sale will have. */
  id: string
  startedAt: string
  items: CartItem[]
}

/** The sale that is being made. It stays if the user goes to another screen, and if the app closes. */
class Cart {
  #sale = $state.raw<Unfinished>(read())
  #selectedIndex = $state(0)
  /** Whether it is from before the app was opened. */
  isFromBefore = $state(false)

  constructor() {
    this.isFromBefore = this.items.length > 0
    this.#selectedIndex = this.items.length - 1
  }

  get id() {
    return this.#sale.id
  }

  get startedAt() {
    return this.#sale.startedAt
  }

  get items() {
    return this.#sale.items
  }

  /** The position of the item that the keys change. */
  get selectedIndex() {
    return Math.min(this.#selectedIndex, this.items.length - 1)
  }

  get totalCents() {
    return this.items.reduce((total, { quantity, priceCents }) => total + quantity * priceCents, 0)
  }

  get units() {
    return this.items.reduce((total, { quantity }) => total + quantity, 0)
  }

  /** Adds units of a product, and selects it. */
  add(
    { id, name }: Pick<Product, 'id' | 'name'>,
    priceCents: number,
    quantity: number,
    { isPriceAsked = false, unlisted }: Pick<Partial<CartItem>, 'isPriceAsked' | 'unlisted'> = {},
  ) {
    if (quantity < 1) return
    const index = this.items.findIndex((item) => item.productId === id && item.priceCents === priceCents)
    if (index >= 0) {
      this.select(index)
      this.setQuantity(index, this.items[index].quantity + quantity)
      return
    }
    const item = { productId: id, name, quantity: Math.min(quantity, MAX_QUANTITY), priceCents, isPriceAsked, unlisted }
    this.#save([...this.items, item])
    this.select(this.items.length - 1)
  }

  /** Adds units of something that is not in the inventory and was already scanned for this sale. It returns whether there was any. */
  addAgain(barcode: string, quantity: number): boolean {
    const item = this.items.findLast(({ unlisted }) => unlisted?.barcode === barcode)
    if (item) this.add({ id: item.productId, name: item.name }, item.priceCents, quantity, item)
    return item !== undefined
  }

  select(index: number) {
    if (this.items[index]) this.#selectedIndex = index
  }

  /** Without units, the item goes away. */
  setQuantity(index: number, quantity: number) {
    this.#save(
      this.items.flatMap((item, position) => {
        if (position !== index) return [item]
        return quantity > 0 ? [{ ...item, quantity: Math.min(quantity, MAX_QUANTITY) }] : []
      }),
    )
  }

  clear() {
    this.#save([])
  }

  /** Makes it another sale, because the one with this ID is already saved. */
  useAnotherId() {
    this.#sale = { ...this.#sale, id: crypto.randomUUID() }
    this.#save(this.items)
  }

  /**
   * Reads its products again, because the user may come from changing them. What was deleted, or
   * cannot be read, stays as it was: the customer already has it.
   */
  async refresh() {
    const ids = new Set(this.items.map(({ productId }) => productId))
    await Promise.all(
      [...ids].map(async (id) => {
        const product = await getProduct(id).catch(() => undefined)
        if (product) this.#save(this.items.map((item) => (item.productId === id ? update(item, product) : item)))
      }),
    )
  }

  #save(items: CartItem[]) {
    if (this.items.length === 0) this.#sale = { id: crypto.randomUUID(), startedAt: new Date().toISOString(), items }
    else this.#sale = { ...this.#sale, items }
    if (items.length === 0) this.isFromBefore = false
    localStorage.setItem(STORAGE_KEY, JSON.stringify(this.#sale))
  }
}

/** Returns an item with what its product is now. */
function update(before: CartItem, { name, priceCents }: Product): CartItem {
  // Somebody added it to the inventory meanwhile.
  const item = { ...before, unlisted: undefined }
  if (!priceCents || item.isPriceAsked) return { ...item, name }
  const first = item.previousCents ?? item.priceCents
  return { ...item, name, priceCents, previousCents: first === priceCents ? undefined : first }
}

/** Reads the sale that was not finished. What it cannot read, as that of another version, is lost. */
function read(): Unfinished {
  const nothing = { id: '', startedAt: '', items: [] }
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null')
    return isUnfinished(saved) ? saved : nothing
  } catch {
    return nothing
  }
}

function isUnfinished(value: unknown): value is Unfinished {
  if (typeof value !== 'object' || value === null) return false
  const { id, startedAt, items } = value as Partial<Unfinished>
  return typeof id === 'string' && !Number.isNaN(Date.parse(startedAt ?? '')) && Array.isArray(items) && items.every(isCartItem)
}

const isCartItem = (item: Partial<CartItem> | null) =>
  typeof item?.productId === 'string' &&
  typeof item.name === 'string' &&
  Number.isSafeInteger(item.quantity) &&
  Number.isSafeInteger(item.priceCents) &&
  typeof item.isPriceAsked === 'boolean' &&
  (item.unlisted === undefined || typeof item.unlisted?.barcode === 'string')

export const cart = new Cart()
