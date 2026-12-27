import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { expect, test, type Page } from '@playwright/test'
import { createProduct, deleteEverything, fakeInternet } from './backend'

const COOKIES = '7790040147720'
const COFFEE = '7790150495650'
const PHOTO = `data:image/webp;base64,${readFileSync(resolve(import.meta.dirname, 'fixtures/cafe.webp'), 'base64')}`
const COOKIES_MATCH = {
  name: 'Galletitas surtidas',
  nameSource: 'Carrefour',
  imageUrl: PHOTO,
  imageSource: 'Carrefour',
}

const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const barcode = (page: Page) => field(page, 'Código de barras')
const photo = (page: Page) => page.getByRole('img', { name: 'Foto' })

/** Opens the form of a new product, ready to scan. */
async function openForm(page: Page) {
  await page.goto('/#/inventory/product')
  await expect(barcode(page)).toBeFocused()
}

/** A scanner writes the code and ends with Enter. */
async function scan(page: Page, code: string) {
  await page.keyboard.type(code)
  await page.keyboard.press('Enter')
}

test.beforeEach(({ request }) => deleteEverything(request))

test('scanning a new product leaves only its cost to write', async ({ page }) => {
  await fakeInternet(page, { [COOKIES]: COOKIES_MATCH })
  await page.goto('/#/inventory')
  await page.keyboard.press('NumpadAdd')
  await expect(barcode(page)).toBeFocused()
  await scan(page, COOKIES)

  await expect(page.getByText('Nombre y foto de Carrefour.')).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Galletitas surtidas')
  await expect(photo(page)).toBeVisible()
  await expect(field(page, 'Costo de compra')).toBeFocused()
  await scan(page, '1000')
  await expect(field(page, 'Cantidad')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Agregaste Galletitas surtidas.')).toBeVisible()
  await page.keyboard.press('Escape')

  const item = page.getByRole('listitem')
  await expect(item).toHaveText(/Galletitas surtidas\s*\$ 1\.210/)
  await expect.poll(() => item.locator('img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  await page.keyboard.press('Enter')
  await expect(barcode(page)).toHaveValue(COOKIES)
})

test('what the user writes while it searches stays', async ({ page }) => {
  let answer = () => {}
  await fakeInternet(page, { [COOKIES]: COOKIES_MATCH }, new Promise((resolve) => (answer = resolve)))
  await openForm(page)
  await scan(page, COOKIES)
  await expect(page.getByText('Buscando el nombre y la foto…')).toBeVisible()
  await expect(field(page, 'Nombre')).toBeFocused()
  await page.keyboard.type('Surtido')
  answer()
  await expect(photo(page)).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Surtido')
  await expect(field(page, 'Nombre')).toBeFocused()
})

test('another barcode takes back what the one before filled in', async ({ page }) => {
  await fakeInternet(page, {
    [COOKIES]: COOKIES_MATCH,
    [COFFEE]: { name: 'CAFE TORRADO', nameSource: 'Precios Claros' },
  })
  await openForm(page)
  await scan(page, COOKIES)
  await expect(photo(page)).toBeVisible()

  await barcode(page).selectText()
  await scan(page, COFFEE)
  await expect(page.getByText('Nombre de Precios Claros. Falta la foto.')).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('CAFE TORRADO')
  await expect(photo(page)).toHaveCount(0)

  await barcode(page).selectText()
  await scan(page, 'LAP/001')
  await expect(page.getByText('No está en internet. Completalo a mano.')).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('')
  await expect(field(page, 'Nombre')).toBeFocused()

  // What the user corrects is theirs.
  await barcode(page).selectText()
  await scan(page, COFFEE)
  await expect(field(page, 'Nombre')).toHaveValue('CAFE TORRADO')
  await field(page, 'Nombre').fill('Café torrado')
  await barcode(page).selectText()
  await scan(page, COOKIES)
  await expect(photo(page)).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Café torrado')
})

test('a barcode of the inventory leads to its product', async ({ page, request }) => {
  await fakeInternet(page, { [COFFEE]: { name: 'Café', nameSource: 'Día' } })
  await createProduct(request, 'Surtido', { barcode: COOKIES })
  await openForm(page)
  await scan(page, COOKIES)
  await expect(barcode(page)).toHaveAccessibleDescription('Ya está en tu inventario: Surtido')
  await expect(barcode(page)).toBeFocused()

  // The next scan takes the place of that one.
  await scan(page, COFFEE)
  await expect(field(page, 'Nombre')).toHaveValue('Café')
  await expect(page.getByRole('link', { name: 'Abrir' })).toHaveCount(0)

  await barcode(page).selectText()
  await scan(page, COOKIES)
  await expect(page.getByRole('link', { name: 'Abrir' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Editar producto' })).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Surtido')
})

test('does not save a barcode that another product has', async ({ page, request }) => {
  await fakeInternet(page, {})
  await createProduct(request, 'Surtido', { barcode: COOKIES })
  await createProduct(request, 'Goma')
  await page.goto('/#/inventory')
  await page.getByRole('link', { name: /Goma/ }).click()
  await barcode(page).fill(COOKIES)
  await page.keyboard.press('Tab')
  await expect(barcode(page)).toHaveAccessibleDescription('Ya está en tu inventario: Surtido')
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByRole('alert')).toHaveText('Ese código de barras ya es de otro producto')
})

test('completes a product that was loaded without a photo', async ({ page, request }) => {
  await fakeInternet(page, { [COOKIES]: COOKIES_MATCH })
  await createProduct(request, 'Surtido', { barcode: COOKIES })
  await page.goto('/#/inventory')
  await page.getByRole('link', { name: /Surtido/ }).click()
  await expect(field(page, 'Costo de compra')).toBeFocused()
  await barcode(page).press('Enter')
  await expect(photo(page)).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Surtido')
})

test('without internet, everything can be written by hand', async ({ page }) => {
  await page.route('**/api/barcodes/*/match', (route) =>
    route.fulfill({ status: 503, json: { error: { code: 'internet_unavailable', message: '' } } }),
  )
  await openForm(page)
  await scan(page, COOKIES)
  await expect(page.getByText('No hay conexión a internet. Completalo a mano.')).toBeVisible()
  await expect(field(page, 'Nombre')).toBeFocused()
  await page.keyboard.type('Surtido')
  await page.keyboard.press('Tab')
  await scan(page, '100')
  await page.keyboard.press('Enter')
  await expect(page.getByText('Agregaste Surtido.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listitem')).toContainText('Surtido')
})

test('scanning in the inventory opens the product, or adds it', async ({ page, request }) => {
  await fakeInternet(page, { [COFFEE]: { name: 'Café', nameSource: 'Día' } })
  await createProduct(request, 'Surtido', { barcode: COOKIES })
  await createProduct(request, 'Goma')
  await page.goto('/#/inventory')
  const items = page.getByRole('listitem')
  await expect(items).toHaveCount(2)
  await scan(page, COOKIES)
  await expect(page.getByRole('heading', { name: 'Editar producto' })).toBeVisible()
  await expect(barcode(page)).toHaveValue(COOKIES)
  await page.keyboard.press('Escape')
  await expect(items).toHaveCount(2)

  // What was written in the search stays, and by hand it finds the same.
  await page.keyboard.press('F3')
  await page.keyboard.type(COFFEE, { delay: 60 })
  await expect(page.getByText(`Ningún producto tiene el código ${COFFEE}. Con + lo agregás.`)).toBeVisible()
  await scan(page, COFFEE)
  await expect(barcode(page)).toHaveValue(COFFEE)
  await expect(field(page, 'Nombre')).toHaveValue('Café')
  await expect(field(page, 'Costo de compra')).toBeFocused()
})

test('a QR of GS1 gives the barcode of its product', async ({ page, request }) => {
  const link = (code: string) => `https://example.com/01/0${code}?17=271231`
  await fakeInternet(page, { [COOKIES]: COOKIES_MATCH })
  await openForm(page)
  await scan(page, link(COOKIES))
  await expect(field(page, 'Nombre')).toHaveValue('Galletitas surtidas')
  await expect(barcode(page)).toHaveValue(COOKIES)

  await createProduct(request, 'Café', { barcode: COFFEE })
  await page.goto(`/#/inventory?search=${encodeURIComponent(link(COFFEE))}`)
  await expect(page.getByRole('listitem')).toHaveText(/Café/)
})
