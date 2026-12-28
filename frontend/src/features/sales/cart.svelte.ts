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
  /** Whether something that it had could not be read, such as because another version of the app wrote it. */
  isIncomplete?: boolean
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

  /** Whether it had something more, which the user has to add again. */
  get isIncomplete() {
    return this.#sale.isIncomplete ?? false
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
    if (this.items.length === 0) {
      const isIncomplete = this.isIncomplete && items.length > 0
      this.#sale = { id: crypto.randomUUID(), startedAt: new Date().toISOString(), items, isIncomplete }
    } else this.#sale = { ...this.#sale, items, isIncomplete: this.isIncomplete && items.length > 0 }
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

/**
 * Reads the sale that was not finished, which another version of the app may have written. What it does not understand of an
 * item does not lose the others, and the sale says that it is incomplete: charging less without knowing would be worse.
 */
function read(): Unfinished {
  const text = localStorage.getItem(STORAGE_KEY)
  const nothing = { id: '', startedAt: '', items: [] }
  if (text === null) return nothing
  let saved: Loose<Unfinished> | null
  try {
    saved = JSON.parse(text)
  } catch {
    return { ...nothing, isIncomplete: true }
  }
  if (!Array.isArray(saved?.items)) return { ...nothing, isIncomplete: true }
  const items = saved.items.map(readItem)
  const known = items.filter((item) => item !== undefined)
  return {
    id: typeof saved.id === 'string' && saved.id ? saved.id : crypto.randomUUID(),
    startedAt: Number.isNaN(Date.parse(String(saved.startedAt))) ? new Date().toISOString() : String(saved.startedAt),
    items: known,
    isIncomplete: saved.isIncomplete === true || known.length < items.length,
  }
}

type Loose<T> = { [Key in keyof T]?: unknown }

/** Returns nothing if it does not say what to charge. What is less important has a value for when it is not there. */
function readItem(value: Loose<CartItem> | null): CartItem | undefined {
  const { productId, name, quantity, priceCents, isPriceAsked, previousCents, unlisted } = value ?? {}
  if (typeof productId !== 'string' || typeof name !== 'string' || !isCount(quantity) || quantity < 1 || !isCount(priceCents)) return
  const barcode = (unlisted as Loose<{ barcode: string }> | null | undefined)?.barcode
  return {
    productId,
    name,
    quantity,
    priceCents,
    isPriceAsked: isPriceAsked === true,
    previousCents: isCount(previousCents) ? previousCents : undefined,
    unlisted: unlisted ? { barcode: typeof barcode === 'string' ? barcode : '' } : undefined,
  }
}

const isCount = (value: unknown): value is number => Number.isSafeInteger(value)

export const cart = new Cart()
