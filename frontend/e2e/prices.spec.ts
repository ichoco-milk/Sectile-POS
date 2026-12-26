import { expect, test, type Page } from '@playwright/test'
import type { Offer } from '../src/contract'
import { deleteEverything, fakeInternet } from './backend'

const YERBA = '7793704000928'
const SMALL = '7793704000911'

const offer = (barcode: string, pesos: number, more: Partial<Offer> = {}): Offer => ({
  name: barcode === YERBA ? 'Yerba Playadito 1 kg' : 'Yerba Playadito 500 g',
  barcode,
  priceCents: pesos * 100,
  url: '',
  chainCount: 0,
  ...more,
})

/** Answers with what each store sells, once it is ready. A store without offers fails. */
async function fakeStores(page: Page, stores: Record<string, Offer[]>, ready: Record<string, Promise<void>> = {}) {
  const asked: string[] = []
  await page.route('**/api/prices/**', async (route) => {
    const url = new URL(route.request().url())
    const store = decodeURIComponent(url.pathname.split('/').at(-1)!)
    asked.push(`${store}?${decodeURIComponent(url.search.slice(1))}`)
    await ready[store]
    if (stores[store]) await route.fulfill({ json: { offers: stores[store] } })
    else await route.fulfill({ status: 503, json: { error: { code: 'internet_unavailable', message: '' } } })
  })
  return asked
}

function gate() {
  let open = () => {}
  return { ready: new Promise<void>((resolve) => (open = resolve)), open: () => open() }
}

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Precios online' })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })

test.beforeEach(async ({ page, request }) => {
  page.on('pageerror', (error) => {
    throw error
  })
  await deleteEverything(request)
  await fakeInternet(page, {})
})

test('suggests the price in the middle of those of the stores', async ({ page }) => {
  const [carrefour, jumbo] = [gate(), gate()]
  const asked = await fakeStores(
    page,
    {
      Carrefour: [offer(YERBA, 5209, { url: 'https://www.carrefour.com.ar/yerba/p' })],
      Día: [offer(YERBA, 4000)],
      Jumbo: [offer(YERBA, 5341)],
      'Precios Claros': [offer(YERBA, 5208, { chainCount: 12 })],
    },
    { Carrefour: carrefour.ready, Jumbo: jumbo.ready, Día: carrefour.ready, ChangoMás: carrefour.ready, 'Precios Claros': carrefour.ready },
  )
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('Yerba')
  await field(page, 'Código de barras').fill(YERBA)
  await field(page, 'Costo de compra').fill('6000')
  await page.keyboard.press('F3')
  // Three are shown, and the others are counted.
  await expect(dialog(page).getByText('Buscando en Carrefour…')).toBeVisible()
  await expect(dialog(page).locator('[data-site]')).toHaveCount(3)
  await expect(dialog(page).locator('[data-more]')).toHaveText('+2')
  carrefour.open()
  await expect(dialog(page).getByText('Buscando en Jumbo…')).toBeVisible()
  await expect(dialog(page).locator('[data-site]')).toHaveCount(1)
  jumbo.open()
  await expect(dialog(page).getByText('Sin respuesta de ChangoMás.')).toBeVisible()
  await expect(dialog(page).getByText('Precios Claros, precio del medio de 12 cadenas')).toBeVisible()
  await expect(dialog(page).getByRole('button', { name: 'Ver en Carrefour' })).toBeVisible()
  await expect(dialog(page).getByText('No cubre tu costo')).toBeVisible()
  expect(asked).toHaveLength(5)
  expect(asked[0]).toBe(`Carrefour?barcode=${YERBA}`)

  await dialog(page).getByRole('button', { name: 'Usar $ 5.210' }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('combobox', { name: 'Precio de venta' })).toHaveValue('5210')
  // Nothing is saved until the user does.
  await expect(page.getByRole('heading', { name: 'Nuevo producto' })).toBeVisible()
})

test('looks for a name, and joins what is the same product', async ({ page }) => {
  const asked = await fakeStores(page, {
    Carrefour: [offer(SMALL, 2790), offer(YERBA, 5209)],
    Día: [offer(YERBA, 5208)],
    ChangoMás: [],
    Jumbo: [],
  })
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('yerba playadito')
  await page.keyboard.press('F3')
  await expect(dialog(page).getByRole('heading', { level: 3 })).toHaveText(['Yerba Playadito 1 kg', 'Yerba Playadito 500 g'])
  expect(asked.toSorted()[0]).toBe('Carrefour?text=yerba+playadito')
  expect(asked).toHaveLength(4)

  // Enter searches again, and does not save the product.
  await field(page, 'Código de barras o nombre').fill('otra cosa')
  await page.keyboard.press('Enter')
  await expect.poll(() => asked.length).toBe(8)
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()
  await expect(field(page, 'Nombre')).toHaveValue('yerba playadito')
})

test('offers to look for the name if nobody sells the barcode, and tells when there is no internet', async ({ page }) => {
  const stores: Record<string, Offer[]> = { Carrefour: [], Día: [], ChangoMás: [], Jumbo: [], 'Precios Claros': [] }
  const asked = await fakeStores(page, stores)
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('Yerba')
  await field(page, 'Código de barras').fill(YERBA)
  await page.keyboard.press('F3')
  await expect(dialog(page).getByText('Ningún supermercado lo tiene a la venta.')).toBeVisible()
  for (const store of Object.keys(stores)) delete stores[store]
  await dialog(page).getByRole('button', { name: 'Buscar por el nombre' }).click()
  await expect(dialog(page).getByText('No hay conexión a internet')).toBeVisible()
  expect(asked.at(-1)).toContain('text=Yerba')
})

test('shows which sites it is waiting for after a scan', async ({ page }) => {
  const answer = gate()
  await fakeInternet(page, { [YERBA]: { name: 'Yerba', nameSource: 'Día' } }, answer.ready)
  let sites = ['Carrefour', 'Día', 'ChangoMás', 'Jumbo']
  await page.route('**/api/barcodes/*/match/pending', (route) => route.fulfill({ json: { sites } }))
  await page.goto('/#/inventory/product')
  await expect(field(page, 'Código de barras')).toBeFocused()
  await page.keyboard.type(YERBA)
  await page.keyboard.press('Enter')
  await expect(page.getByText('Buscando el nombre y la foto en Carrefour…')).toBeVisible()
  await expect(page.locator('[data-more]')).toHaveText('+1')
  sites = ['Precios Claros']
  await expect(page.getByText('Buscando el nombre y la foto en Precios Claros…')).toBeVisible()
  answer.open()
  await expect(page.getByText('Nombre de Día. Falta la foto.')).toBeVisible()
  await expect(page.locator('main img[src*="data:image"], main img[src*="dia"]')).toBeVisible()
  await expect(page.locator('[data-site]')).toHaveCount(0)
})
