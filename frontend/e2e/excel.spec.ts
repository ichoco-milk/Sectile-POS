import { readFile } from 'node:fs/promises'
import { resolve } from 'node:path'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import type { Product, ProductsResponse } from '../src/contract'
import { createProduct, createVariable, deleteEverything, sellProduct } from './backend'

const YERBA = '7790387000016'

/**
 * As LibreOffice saves it: the products are in its second sheet, below a title, and one of the barcodes was rounded. The
 * price of the pencil is =ROUNDUP(C5*1.5,-2).
 */
const LIST = resolve(import.meta.dirname, 'fixtures', 'lista.xlsx')

const chooseFile = (page: Page, file: string | string[]) => page.locator('input[type=file]').setInputFiles(file)
const row = (page: Page, text: string) => page.getByRole('listitem').filter({ hasText: text })

/** Clicks what exports, and returns the file and its name. */
async function download(page: Page, click: () => Promise<void>) {
  const [saved] = await Promise.all([page.waitForEvent('download'), click()])
  return { path: await saved.path(), name: saved.suggestedFilename() }
}

async function productsByName(request: APIRequestContext): Promise<Record<string, Product>> {
  const { products }: ProductsResponse = await (await request.get('/api/products')).json()
  return Object.fromEntries(products.map((product) => [product.name, product]))
}

test.beforeEach(async ({ page, request }) => {
  page.on('pageerror', (error) => {
    throw error
  })
  await deleteEverything(request)
})

test('exports the products, and importing that file again only touches what is missing', async ({ page, request }) => {
  await createVariable(request, 'GANANCIA', '30%')
  const yerba = await createProduct(request, 'Yerba', { barcode: YERBA, costCents: 200_000, formula: 'IVA + GANANCIA', quantity: 5 })
  await page.goto('/#/inventory')
  await expect(page.getByRole('link', { name: /Yerba/ })).toBeVisible()
  await page.keyboard.press('F10')
  const { path, name } = await download(page, () => page.getByRole('button', { name: 'Exportar productos' }).click())
  expect(name).toMatch(/^productos \d{4}-\d\d-\d\d\.xlsx$/)
  await expect(page.getByRole('status')).toContainText(name)

  // What is sold meanwhile does not count as a change.
  await sellProduct(request, yerba, 2)
  await chooseFile(page, path)
  await expect(page.getByText('No hay nada para importar: 1 queda igual.')).toBeVisible()
  await expect(page.getByRole('button', { name: /Importar/ })).toHaveCount(0)
  await expect(page.getByRole('combobox')).toHaveCount(0)

  // Another shop does not have the product, and gets it with its formula.
  await deleteEverything(request)
  await createVariable(request, 'GANANCIA', '50%')
  await chooseFile(page, path)
  await expect(page.getByText('GANANCIA tiene otro valor en el Excel.')).toBeVisible()
})

test('imports the file of another program, after showing what changes', async ({ page, request }) => {
  await createProduct(request, 'Yerba', { barcode: YERBA, costCents: 150_000, formula: 'IVA', quantity: 5 })
  await createProduct(request, 'Lápiz negro', { formula: '400', quantity: 1 })
  await page.goto('/#/inventory/excel')
  await chooseFile(page, LIST)

  // It found the sheet and its columns.
  await expect(page.getByLabel('Hoja')).toHaveValue('Lista')
  await expect(page.getByLabel('Costo de compra').locator('option:checked')).toHaveText('C: P. Costo (2000)')
  await expect(row(page, 'Galletitas')).toContainText('Excel arruinó el código de barras (7,79E+12)')
  await expect(row(page, 'Alfajor')).toContainText('Precio de venta: $ 650 (30%)')
  await expect(row(page, 'Fila 4')).toContainText('$ 1.500 → $ 2.000')
  await expect(row(page, 'Fila 4')).toContainText('$ 1.815 (IVA) → $ 2.800 (40%)')

  // Only the user knows whether it is the same pencil.
  await page.getByRole('button', { name: 'Importar 2 productos' }).click()
  await expect(page.getByRole('radiogroup').first()).toHaveAccessibleDescription('Elegí una opción')
  await page.getByText('Son los mismos', { exact: true }).click()
  await expect(row(page, 'Lápiz negro')).toContainText('El POS no puede tener la fórmula =ROUNDUP(C5*1.5,-2)')
  await expect(row(page, 'Lápiz negro')).not.toContainText('Cantidad')
  await page.getByText('Usar las del Excel', { exact: true }).click()
  await expect(row(page, 'Lápiz negro')).toContainText('Cantidad: 1 → 40')

  await page.getByRole('button', { name: 'Importar 3 productos' }).click()
  await expect(page.getByRole('status').first()).toContainText('Listo: 1 producto nuevo y 2 productos cambiados.')
  const products = await productsByName(request)
  expect(Object.keys(products).sort()).toEqual(['Alfajor', 'Lápiz negro', 'Yerba 1 kg'])
  expect(products['Yerba 1 kg']).toMatchObject({ barcode: YERBA, costCents: 200_000, formula: '40%', priceCents: 280_000, quantity: 12 })
  expect(products['Lápiz negro']).toMatchObject({ costCents: 30_000, formula: '500', quantity: 40 })
  await page.keyboard.press('Enter')
  await expect(page.getByRole('link', { name: /Alfajor/ })).toBeVisible()
})

test('the user says what each column has', async ({ page }) => {
  await page.goto('/#/inventory/excel')
  await chooseFile(page, LIST)
  await expect(page.getByText('Entran 3 productos nuevos')).toBeVisible()
  // The one that had that column is left without it.
  await page.getByLabel('Precio de venta').selectOption({ label: 'C: P. Costo (2000)' })
  await expect(page.getByLabel('Costo de compra').locator('option:checked')).toHaveText('No está')
  await expect(row(page, 'Alfajor')).toContainText('Precio de venta: $ 500')
  await page.getByLabel('Hoja').selectOption('Notas')
  await expect(page.getByText('No encontramos productos en esta hoja.')).toBeVisible()
})

test('says why a file cannot be read, and tries with another one', async ({ page }) => {
  await page.goto('/#/inventory/excel')
  const chooseText = (content: string) =>
    page.locator('input[type=file]').setInputFiles({ name: 'lista.xlsx', mimeType: '', buffer: Buffer.from(content, 'latin1') })
  await chooseText('Nombre;Precio')
  await expect(page.getByRole('alert')).toContainText('No pudimos leer ese archivo')
  await chooseText('\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1')
  await expect(page.getByRole('alert')).toContainText('.xls')
  await chooseFile(page, LIST)
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByText('Entran 3 productos nuevos')).toBeVisible()
})

test('shows again what the import does if something changed meanwhile', async ({ page, request }) => {
  await page.goto('/#/inventory/excel')
  await chooseFile(page, LIST)
  await expect(page.getByText('Entran 3 productos nuevos')).toBeVisible()
  await createProduct(request, 'Yerba', { barcode: YERBA, formula: '900' })
  await page.getByRole('button', { name: 'Importar 3 productos' }).click()
  await expect(page.getByRole('alert')).toContainText('Algo cambió en el POS')
  await expect(page.getByText('Entran 2 productos nuevos')).toBeVisible()
  await page.getByRole('button', { name: 'Importar 3 productos' }).click()
  await expect(page.getByRole('status').first()).toContainText('Listo')
})

test('exports the sales of some days', async ({ page }) => {
  await page.goto('/#/sales')
  await expect(page.getByLabel('Día', { exact: true })).not.toHaveValue('')
  await page.keyboard.press('F10')
  const dialog = page.getByRole('dialog', { name: 'Exportar ventas a Excel' })
  await dialog.getByLabel('Desde').fill('2026-02-10')
  await dialog.getByLabel('Hasta').fill('2026-02-01')
  await dialog.getByRole('button', { name: 'Exportar' }).click()
  await expect(dialog.getByLabel('Hasta')).toHaveAccessibleDescription('Es antes que el primer día')
  await dialog.getByLabel('Hasta').fill('2026-02-20')
  const { name } = await download(page, () => dialog.getByRole('button', { name: 'Exportar' }).click())
  expect(name).toBe('ventas 2026-02-10 a 2026-02-20.xlsx')
  await expect(dialog).toBeHidden()
})

test('exports the products in parts, and reads them together', async ({ page, request }) => {
  for (let i = 0; i < 101; i++) await createProduct(request, `Producto ${String(i).padStart(3, '0')}`, { formula: '900' })
  await page.goto('/#/inventory/excel')
  await page.getByText('Dividir por filas', { exact: true }).click()
  const rows = page.getByLabel('Filas por archivo, como máximo')
  await rows.fill('50')
  await page.keyboard.press('Enter')
  await expect(rows).toHaveAccessibleDescription('Tiene que ser un número entre 100 y 1.048.575')
  await rows.fill('100')
  const { path, name } = await download(page, () => page.keyboard.press('Enter'))
  expect(name).toMatch(/^productos \d{4}-\d\d-\d\d\.zip$/)
  await expect(page.getByRole('status')).toContainText('Adentro están las partes')

  await chooseFile(page, path)
  await expect(page.getByRole('heading', { name: '2 archivos' })).toBeVisible()
  await expect(page.getByText('No hay nada para importar: 101 quedan igual.')).toBeVisible()
})

test('imports several files at once, and says of which one each row is', async ({ page }) => {
  const buffer = await readFile(LIST)
  await page.goto('/#/inventory/excel')
  // They go in the order of their names.
  await page.locator('input[type=file]').setInputFiles(['lista 10.xlsx', 'lista 2.xlsx'].map((name) => ({ name, mimeType: '', buffer })))
  await expect(page.getByText('lista 2.xlsx, lista 10.xlsx')).toBeVisible()
  const repeated = row(page, 'Es el mismo que el de la fila 4 de lista 2.xlsx')
  await expect(repeated).toContainText('lista 10.xlsx')
  await page.getByRole('button', { name: /^Importar \d+ productos$/ }).click()
  await expect(page.getByRole('status').first()).toContainText('Listo')
})

test('says when some files are not parts of the same list', async ({ page }) => {
  await page.goto('/#/inventory/excel')
  const { path } = await download(page, () => page.getByRole('button', { name: 'Exportar productos' }).click())
  const own = { name: 'productos.xlsx', mimeType: '', buffer: await readFile(path) }
  const other = { name: 'lista.xlsx', mimeType: '', buffer: await readFile(LIST) }
  await page.locator('input[type=file]').setInputFiles([own, other])
  await expect(page.getByRole('alert')).toContainText('no tienen las mismas columnas')
})

test('nothing else can be used while it exports, and it can be cancelled', async ({ page }) => {
  await page.route('**/api/excel/products*', () => {}) // It never answers.
  await page.goto('/#/inventory')
  await page.goto('/#/inventory/excel')
  await page.getByRole('button', { name: 'Exportar productos' }).click()
  const dialog = page.getByRole('dialog', { name: 'Preparando el archivo…' })
  await expect(dialog.getByRole('progressbar')).toBeVisible()
  await page.goBack()
  await page.keyboard.press('F10')
  await expect(page).toHaveURL(/#\/inventory\/excel$/)
  await expect(dialog).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Exportar productos' })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(/#\/inventory$/)
})

test('an import has to end before anything else', async ({ page }) => {
  let finish = () => {}
  const isAllowed = new Promise<void>((resolve) => (finish = resolve))
  await page.route('**/api/excel/products/import', async (route) => {
    await isAllowed
    await route.continue()
  })
  await page.goto('/#/inventory')
  await page.goto('/#/inventory/excel')
  await chooseFile(page, LIST)
  await page.getByRole('button', { name: 'Importar 3 productos' }).click()
  const dialog = page.getByRole('dialog', { name: 'Importando…' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('button')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await page.goBack()
  await expect(dialog).toBeVisible()
  await expect(page).toHaveURL(/#\/inventory\/excel$/)
  finish()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('status').first()).toContainText('Listo: 3 productos nuevos.')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('link', { name: /Alfajor/ })).toBeVisible()
})

test('exports the sales of each month apart, and can be cancelled', async ({ page, request }) => {
  await sellProduct(request, await createProduct(request, 'Yerba', { formula: '900', quantity: 5 }), 1)
  await page.goto('/#/sales')
  await expect(page.getByLabel('Día', { exact: true })).not.toHaveValue('')
  await page.keyboard.press('F10')
  const dialog = page.getByRole('dialog')
  await dialog.getByText('Uno por mes', { exact: true }).click()
  await page.route('**/api/excel/sales*', () => {})
  await dialog.getByRole('button', { name: 'Exportar' }).click()
  await expect(dialog).toHaveAccessibleName('Exportando las ventas…')
  await dialog.getByRole('button', { name: 'Cancelar' }).click()
  await expect(dialog).toBeHidden()

  await page.unroute('**/api/excel/sales*')
  await page.keyboard.press('F10')
  // It has sales of only one month, so there is only one file.
  const { name } = await download(page, () => dialog.getByRole('button', { name: 'Exportar' }).click())
  expect(name).toMatch(/\.xlsx$/)
})
