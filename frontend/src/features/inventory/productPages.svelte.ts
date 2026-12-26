import type { Product, ProductsResponse } from '$contract'

/**
 * Loads the products page by page. The current page stays available while the next
 * one loads, and a response that arrives after a newer request is ignored.
 */
export class ProductPages {
  current = $state.raw<ProductsResponse & { search: string }>()
  error = $state.raw<unknown>()
  /** By position, so that if the selected product goes away, the one that takes its place is. */
  selectedIndex = $state(0)
  readonly selected: Product | undefined = $derived(
    this.current?.products.at(this.selectedIndex) ?? this.current?.products.at(-1),
  )
  #get: (page: number, search: string) => Promise<ProductsResponse>
  #lastRequest = 0

  constructor(get: (page: number, search: string) => Promise<ProductsResponse>) {
    this.#get = get
  }

  async load(page: number, search: string) {
    const request = ++this.#lastRequest
    try {
      const response = await this.#get(page, search)
      if (request !== this.#lastRequest) return
      // What another PC did may have moved the selected product.
      const index = response.products.findIndex(({ id }) => id === this.selected?.id)
      this.current = { ...response, search }
      if (index >= 0) this.selectedIndex = index
      this.error = undefined
    } catch (error) {
      if (request === this.#lastRequest) this.error = error
    }
  }
}
