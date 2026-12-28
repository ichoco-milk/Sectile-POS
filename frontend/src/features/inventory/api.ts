import type {
  BarcodeMatch,
  BarcodeProductsResponse,
  FormulaAnalysis,
  Offer,
  OffersResponse,
  PendingProduct,
  PendingProductsResponse,
  PendingSitesResponse,
  ProductCreatedResponse,
  ProductInput,
  ProductsResponse,
  ProductToChange,
  SeparationInput,
  SeparationsResponse,
} from '$contract'
import { getJson, request } from '$shared/api/client'

/** More than what the backend gives to all the sites together. */
const MATCH_TIMEOUT_MS = 10_000

const getPage = (path: string, page: number, search: string) =>
  getJson<ProductsResponse>(`${path}?${new URLSearchParams({ page: String(page), search })}`)

/** Returns a page of the products that match the search, by name or by barcode, if there is one. */
export const getProducts = (page: number, search = '') => getPage('/api/products', page, search)

/** Like getProducts, for those that were deleted. */
export const getDeletedProducts = (page: number, search: string) => getPage('/api/products/deleted', page, search)

export const getProduct = (id: string) => getJson<ProductToChange>(`/api/products/${id}`)

/** Returns the products of the inventory that have a barcode. It is more than one only if two PCs used it. */
export const getProductsByBarcode = (barcode: string) =>
  getJson<BarcodeProductsResponse>(`/api/barcodes/${encodeURIComponent(barcode)}/products`)

/** Returns what the internet knows about a barcode. */
export const matchBarcode = (barcode: string) =>
  getJson<BarcodeMatch>(`/api/barcodes/${encodeURIComponent(barcode)}/match`, MATCH_TIMEOUT_MS)

/** Returns the sites that the search of a barcode is still waiting for. */
export const getPendingSites = async (barcode: string) =>
  (await getJson<PendingSitesResponse>(`/api/barcodes/${encodeURIComponent(barcode)}/match/pending`)).sites

/** Returns what one store sells with a barcode or with a name, with its price of today. */
export const getOffers = async (store: string, query: { barcode: string } | { text: string }): Promise<Offer[]> =>
  (await getJson<OffersResponse>(`/api/prices/${encodeURIComponent(store)}?${new URLSearchParams(query)}`)).offers

/** Creates a product, or changes the one with that ID. It returns its ID. */
export async function saveProduct(id: string | undefined, input: ProductInput): Promise<string> {
  if (id !== undefined) {
    await request('PUT', `/api/products/${id}`, input)
    return id
  }
  const response: ProductCreatedResponse = await (await request('POST', '/api/products', input)).json()
  return response.id
}

/** Returns what was sold without being in the inventory and is still to be added. */
export const getPendingProducts = async (): Promise<PendingProduct[]> =>
  (await getJson<PendingProductsResponse>('/api/pending-products')).products

/** Adds one of them to the inventory. The units that were sold are already out of those that the user counts. */
export async function addPendingProduct(id: string, input: ProductInput): Promise<string> {
  await request('POST', `/api/pending-products/${id}`, input)
  return id
}

/** Takes one of them out of the list, without adding it. */
export async function dismissPendingProduct(id: string): Promise<void> {
  await request('DELETE', `/api/pending-products/${id}`)
}

/** Takes a product out of the inventory, from where it can be restored. */
export async function deleteProduct(id: string): Promise<void> {
  await request('DELETE', `/api/products/${id}`)
}

/** Brings back a deleted product as it was. */
export async function restoreProduct(id: string): Promise<void> {
  await request('POST', `/api/products/${id}/restore`)
}

/** Returns the ways to separate a product that was joined with others. */
export const getSeparations = (id: string) => getJson<SeparationsResponse>(`/api/products/${id}/separations`)

/** Makes two products of one that was joined by mistake. It returns the ID of the one that goes out of it. */
export async function separateProduct(id: string, input: SeparationInput): Promise<string> {
  const response: ProductCreatedResponse = await (await request('POST', `/api/products/${id}/separate`, input)).json()
  return response.id
}

/** Explains the formula of a price. The cost is null when it is unknown. */
export function analyzePrice(text: string, costCents: number | null) {
  const query = new URLSearchParams({ text, costCents: costCents === null ? '' : String(costCents) })
  return getJson<FormulaAnalysis>(`/api/formulas/price?${query}`)
}

/** Adds made up products, to try the app with many. */
export async function createExamples(count: number): Promise<void> {
  await request('POST', '/api/products/examples', { count })
}

/** Deletes the made up products, except those that were edited. */
export async function deleteExamples(): Promise<void> {
  await request('DELETE', '/api/products/examples')
}
