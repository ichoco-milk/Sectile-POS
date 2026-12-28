import type { APIRequestContext, Page } from '@playwright/test'
import type { BarcodeMatch, ProductInput, ProductPrice } from '../src/contract'

/** Leaves the inventory without products nor pending ones, and with IVA as its only variable. */
export async function deleteEverything(request: APIRequestContext) {
  for (;;) {
    const { products } = await (await request.get('/api/products')).json()
    if (products.length === 0) break
    for (const { id } of products) await request.delete(`/api/products/${id}`)
  }
  const pending = await (await request.get('/api/pending-products')).json()
  for (const { id } of pending.products) await request.delete(`/api/pending-products/${id}`)
  const { variables } = await (await request.get('/api/variables')).json()
  for (const { id } of variables) await request.delete(`/api/variables/${id}`)
  await createVariable(request, 'IVA', '21%', true)
}

type Details = Partial<ProductPrice & Pick<ProductInput, 'barcode' | 'image'>> & { quantity?: number }

export async function createProduct(
  request: APIRequestContext,
  name: string,
  { quantity = 0, costCents = null, formula = '1000', ...details }: Details = {},
): Promise<string> {
  const response = await request.post('/api/products', {
    data: { name, price: { costCents, formula }, quantity: { kind: 'count', amount: quantity }, ...details },
  })
  return (await response.json()).id
}

/** Sells units of a product, even if there are fewer. */
export async function sellProduct(request: APIRequestContext, productId: string, quantity: number) {
  await request.put(`/api/sales/${crypto.randomUUID()}`, {
    data: {
      items: [{ productId, name: 'Vendido', quantity, priceCents: 100_000 }],
      payments: [{ method: 'cash', amountCents: quantity * 100_000, receivedCents: null }],
    },
  })
}

export async function createVariable(request: APIRequestContext, name: string, formula: string, isTax = false): Promise<string> {
  const response = await request.post('/api/variables', { data: { name, definition: { formula, isTax } } })
  return (await response.json()).id
}

/**
 * Answers instead of the internet, which the tests never use. It knows the barcodes that
 * it is given, and waits for `ready` before each answer.
 */
export async function fakeInternet(page: Page, known: Record<string, Partial<BarcodeMatch>>, ready = Promise.resolve()) {
  await page.route('**/api/prices/**', (route) => route.fulfill({ json: { offers: [] } }))
  await page.route('**/api/barcodes/*/match/pending', (route) => route.fulfill({ json: { sites: [] } }))
  await page.route('**/api/barcodes/*/match', async (route) => {
    const barcode = new URL(route.request().url()).pathname.split('/').at(-2)!
    await ready
    await route.fulfill({ json: { name: '', nameSource: '', imageUrl: null, imageSource: '', ...known[barcode] } })
  })
}
