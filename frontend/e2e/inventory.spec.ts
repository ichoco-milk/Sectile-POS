import { resolve } from 'node:path'
import { expect, test, type Page } from '@playwright/test'
import { createVariable, createProduct, deleteEverything, sellProduct } from './backend'

const PAGE_SIZE = 24 // internal/products/products.go
const PHOTO = resolve(import.meta.dirname, 'fixtures/cafe.webp')
/** Of a single pixel. */
const OTHER_PHOTO = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg==',
  'base64',
)

const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const formula = (page: Page) => page.getByRole('combobox', { name: 'Precio de venta' })
// Above it, the form says what was added.
const price = (page: Page) => page.getByRole('status').last()

/** What each line of the calculation of the price says. */
const breakdown = (page: Page) => page.getByLabel('Cómo se calcula').locator('div')

test.beforeEach(({ request }) => deleteEverything(request))

test('creates a product without the mouse, and the next one alike', async ({ page, request }) => {
  await createVariable(request, 'LAPICES', '30%')
  await page.goto('/')
  await page.keyboard.press('Numpad6')
  await expect(page.getByText('Todavía no hay productos.')).toBeVisible()
  await page.keyboard.press('NumpadAdd')

  // Without a barcode, Enter goes on to the name.
  await expect(field(page, 'Código de barras')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(field(page, 'Nombre')).toBeFocused()
  await page.keyboard.type('Lápiz HB')
  await page.keyboard.press('Tab')
  await page.keyboard.type('1000')
  await page.keyboard.press('Tab')
  await expect(formula(page)).toHaveValue('IVA')
  await expect(price(page)).toHaveText('$ 1.210')
  await page.keyboard.type('lap')
  await page.keyboard.press('Enter')
  await page.keyboard.type(' + iva')
  await expect(formula(page)).toHaveValue('LAPICES + IVA')
  await expect(price(page)).toHaveText('$ 1.573')
  await expect(breakdown(page)).toHaveText(['Costo $ 1.000', 'LAPICES: 30% de $ 1.000 + $ 300', 'IVA: 21% de $ 1.300 + $ 273'])
  await page.keyboard.press('Enter')

  // Ready for the next one.
  await expect(page.getByText('Agregaste Lápiz HB.')).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('')
  await expect(field(page, 'Código de barras')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(field(page, 'Nombre')).toBeFocused()
  await page.keyboard.type('Lápiz 2B')
  await page.keyboard.press('Tab')
  await page.keyboard.type('100.5')
  await expect(formula(page)).toHaveValue('LAPICES + IVA')
  await expect(price(page)).toHaveText('$ 158,09')
  await page.keyboard.press('Enter')
  await expect(field(page, 'Cantidad')).toBeFocused()
  await page.keyboard.type('12')
  await page.keyboard.press('Enter')
  await expect(page.getByText('Agregaste Lápiz 2B.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listitem')).toHaveText([/Lápiz 2B/, /Lápiz HB\s*\$ 1\.573/])
  await expect(page.getByRole('listitem').first().getByRole('link')).toBeFocused()

  // Enter opens the selected product.
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Editar producto' })).toBeVisible()
  await expect(field(page, 'Nombre')).toHaveValue('Lápiz 2B')
  await expect(field(page, 'Costo de compra')).toHaveValue('100,50')
})

test('accepts a fixed price without a cost', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('Goma')
  await formula(page).fill('10%')
  await expect(page.getByText('Falta el costo de compra')).toBeVisible()
  await formula(page).fill('100.56')
  await expect(page.getByText('Precio fijo', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByText('Agregaste Goma.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listitem')).toContainText('$ 100,56')
})

test('gives the same price in any order', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await field(page, 'Costo de compra').fill('1000')
  for (const text of ['20% + 3000 - 10%', '3000 - 10% + 20%']) {
    await formula(page).fill(text)
    await expect(price(page)).toHaveText('$ 4.080')
    await expect(breakdown(page).first()).toHaveText('Costo $ 1.000')
    await expect(breakdown(page).last()).toHaveText('Extra + $ 3.000')
  }
})

test('shows what is earned, and warns about a loss', async ({ page }) => {
  await page.goto('/#/inventory/product')
  const profit = page.getByText(/^Ganancia/).locator('..')
  await formula(page).fill('1500')
  await expect(price(page)).toHaveText('$ 1.500')
  await expect(profit).toHaveCount(0)

  // A fixed price has a profit too.
  await field(page, 'Costo de compra').fill('1200')
  await expect(profit).toHaveText(/\$ 300$/)
  await formula(page).fill('21% - 21%')
  await expect(page.getByText('No cubre el costo. Perdés').locator('..')).toHaveText(/\$ 52,92$/)
  await expect(profit).toHaveCount(0)

  // Taxes are not earned: 1200 + 20% is 1440, and 302,40 of tax goes over that.
  await formula(page).fill('IVA + 20%')
  await expect(price(page)).toHaveText('$ 1.742,40')
  await expect(profit).toHaveText(/^Ganancia, sin los \$ 302,40 de impuestos\s*\$ 240$/)
})

test('searches by name while writing', async ({ page, request }) => {
  for (const name of ['Lápiz HB', 'Lapicera azul', 'Goma']) await createProduct(request, name)
  const items = page.getByRole('listitem')
  const search = page.getByRole('searchbox', { name: 'Buscar productos' })
  await page.goto('/#/inventory')
  await expect(items).toHaveCount(3)

  await page.keyboard.press('F3')
  await page.keyboard.type('LAPI')
  await expect(items).toHaveText([/Lapicera azul/, /Lápiz HB/])
  await expect(search).toBeFocused()
  await page.keyboard.type('z 0')
  await expect(page.getByText('Ningún producto coincide con «LAPIz 0».')).toBeVisible()
  await page.keyboard.press('Backspace')
  await expect(items).toHaveText([/Lápiz HB/])

  // Enter goes to the results, and a second one opens the product. Coming back keeps the search.
  await page.keyboard.press('Enter')
  await expect(items.getByRole('link')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(field(page, 'Nombre')).toHaveValue('Lápiz HB')
  await page.keyboard.press('Escape')
  await expect(items).toHaveText([/Lápiz HB/])

  // Escape first clears the search, and only then leaves.
  await page.keyboard.press('F3')
  await page.keyboard.press('Escape')
  await expect(items).toHaveCount(3)
  await expect(search).toHaveValue('')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Sectile POS' })).toBeVisible()
})

test('explains what is missing and keeps what was written', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await formula(page).fill('10% + LAPISES')
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(field(page, 'Nombre')).toHaveAccessibleDescription('Falta completarlo')
  await expect(field(page, 'Nombre')).toBeFocused()
  await expect(formula(page)).toHaveAccessibleDescription('No existe la variable LAPISES')

  await formula(page).fill('10%')
  await expect(field(page, 'Costo de compra')).toHaveAccessibleDescription('Falta completarlo')
  await field(page, 'Costo de compra').fill('mil')
  await expect(field(page, 'Costo de compra')).toHaveAccessibleDescription(/Escribí un número/)
  await expect(field(page, 'Costo de compra')).toHaveValue('mil')
})

test('asks before losing what was written', async ({ page, request }) => {
  const id = await createProduct(request, 'Goma')
  await page.goto(`/#/inventory/product?product=${id}`)
  const title = page.getByRole('heading', { name: 'Editar producto' })
  const question = page.getByRole('dialog', { name: '¿Salir sin guardar?' })

  // Without changes, or with none left, there is nothing to ask.
  await field(page, 'Nombre').fill('Goma grande')
  await field(page, 'Nombre').fill('Goma')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listitem')).toHaveCount(1)

  await page.keyboard.press('Enter')
  await expect(title).toBeVisible()
  await field(page, 'Costo de compra').fill('500')
  await page.keyboard.press('Escape')
  await expect(question).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(question).toBeHidden()
  await expect(field(page, 'Costo de compra')).toHaveValue('500')

  await page.getByRole('button', { name: 'Volver' }).click()
  await question.getByRole('button', { name: 'Salir' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(1)
  expect((await (await request.get(`/api/products/${id}`)).json()).costCents).toBeNull()
})

test('says that a cost is too large, as when a barcode is scanned there', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('Goma')
  await formula(page).fill('100')
  await field(page, 'Costo de compra').fill('7790040147720')
  await page.keyboard.press('Enter')
  await expect(field(page, 'Costo de compra')).toHaveAccessibleDescription('Es demasiado grande')
  await expect(field(page, 'Costo de compra')).toBeFocused()
})

test('saves a photo and shows the new one after changing it', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await field(page, 'Nombre').fill('Café')
  await formula(page).fill('10')
  await page.locator('input[type=file]').setInputFiles(PHOTO)
  await expect(page.getByRole('img', { name: 'Foto' })).toBeVisible()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByText('Agregaste Café.')).toBeVisible()
  await page.keyboard.press('Escape')

  const image = page.getByRole('listitem').locator('img')
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  const before = await image.getAttribute('src')

  await page.getByRole('listitem').getByRole('link').click()
  await page
    .locator('input[type=file]')
    .setInputFiles({ name: 'notes.png', mimeType: 'image/png', buffer: Buffer.from('not an image') })
  await expect(page.getByRole('alert')).toHaveText('No se pudo leer la foto')
  await page.locator('input[type=file]').setInputFiles({ name: 'other.png', mimeType: 'image/png', buffer: OTHER_PHOTO })
  await expect(page.getByRole('alert')).toBeHidden()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1)
  expect(await image.getAttribute('src')).not.toBe(before)
})

test('splits the products into pages and comes back to the same place', async ({ page, request }) => {
  for (let i = 0; i <= PAGE_SIZE; i++) await createProduct(request, `Goma ${i}`)
  await page.goto('/#/inventory')
  await expect(page.getByRole('listitem')).toHaveCount(PAGE_SIZE)

  await page.getByRole('link', { name: 'Siguiente' }).click()
  await expect(page.getByText('Página 2 de 2')).toBeVisible()
  await expect(page.getByRole('listitem')).toHaveCount(1)

  await page.getByRole('link', { name: /Goma 0/ }).click()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByText('Página 2 de 2')).toBeVisible()

  // Emptying the last page leads back to the one before it.
  await page.getByRole('button', { name: 'Eliminar Goma 0' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Eliminar' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(PAGE_SIZE)
  await expect(page.getByRole('navigation')).toHaveCount(0)
})

test('recovers a deleted product as it was', async ({ page, request }) => {
  await createProduct(request, 'Regla')
  await createProduct(request, 'Goma', { quantity: 4, barcode: 'GOMA-1' })
  await page.goto('/#/inventory')
  const items = page.getByRole('listitem')
  await expect(items).toHaveCount(2)
  await page.keyboard.press('NumpadSubtract')
  await expect(page.getByRole('dialog', { name: '¿Eliminar Goma?' })).toContainText('Lo podés recuperar')
  await page.keyboard.press('Enter')
  await expect(items).toHaveText([/Regla/])

  // The last one to be deleted goes first.
  await page.keyboard.press('F8')
  await expect(page.getByRole('heading', { name: 'Productos eliminados' })).toBeVisible()
  await expect(items.first()).toContainText('Goma')
  await expect(items.first()).toContainText('x4')
  await expect(items.first().getByRole('button')).toBeFocused()

  // Its barcode may be of another product by now.
  const other = await createProduct(request, 'Goma nueva', { barcode: 'GOMA-1' })
  const dialog = page.getByRole('dialog', { name: '¿Recuperar Goma?' })
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect(dialog.getByRole('alert')).toHaveText('Ese código de barras ya es de otro producto')
  await page.keyboard.press('Escape')
  await request.delete(`/api/products/${other}`)

  await page.getByRole('searchbox').fill('GOMA-1')
  await page.keyboard.press('Enter')
  await expect(items).toHaveCount(2)
  await page.keyboard.press('ArrowRight')
  await expect(items.last().getByRole('button')).toBeFocused()
  await page.keyboard.press('NumpadAdd')
  await expect(dialog).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(items).toHaveText([/Goma nueva/])
  await expect(items.getByRole('button')).toBeFocused()

  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Inventario' })).toBeVisible()
  await expect(items).toHaveText([/Goma/, /Regla/])
  await expect(items.first()).toContainText('x4')
})

test('keeps the dialog open when deleting fails', async ({ page, request }) => {
  await createProduct(request, 'Goma')
  await page.goto('/#/inventory')
  await page.route('/api/products/*', (route) =>
    route.fulfill({ status: 503, json: { error: { code: 'database_unavailable', message: '' } } }),
  )
  await page.getByRole('button', { name: 'Eliminar Goma' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Eliminar' }).click()
  await expect(page.getByRole('dialog').getByRole('alert')).toHaveText('Base de datos no disponible')
  await page.getByRole('dialog').getByRole('button', { name: 'Cancelar' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(1)
})

test('counts the units with operations', async ({ page, request }) => {
  const id = await createProduct(request, 'Goma', { quantity: 5 })
  const saved = async () => (await (await request.get(`/api/products/${id}`)).json()).quantity
  await page.goto(`/#/inventory/product?product=${id}`)
  // The cost is what changes most.
  await expect(field(page, 'Costo de compra')).toBeFocused()
  const quantity = field(page, 'Cantidad')
  await expect(quantity).toHaveValue('5')

  const write = async (text: string) => {
    await page.keyboard.press('Control+Numpad2')
    await page.keyboard.type(text)
  }
  await write('+1+1')
  await expect(page.getByText('= 7', { exact: true })).toBeVisible()
  // Leaving the field applies them once.
  for (const [text, result] of [['', '7'], ['*2', '14'], ['/7', '2'], ['-1-1', '0'], ['3+1*2', '8'], ['+1', '9']]) {
    if (text) await write(text)
    await page.keyboard.press('Tab')
    await expect(quantity).toHaveValue(result)
  }

  for (const [text, error] of [
    ['1.5', 'Solo números enteros, y + − * /'],
    ['5+', 'Solo números enteros, y + − * /'],
    ['/2', 'No da un número entero'],
    ['/0', 'No da un número entero'],
    ['-10', 'No puede ser menos de 0'],
    ['*1000000000', 'Es demasiado grande'],
  ]) {
    await write(text)
    await page.keyboard.press('Enter')
    await expect(quantity).toHaveAccessibleDescription(error)
    await expect(quantity).toBeFocused()
  }
  expect(await saved()).toBe(5)

  // At the pace of a person: Enter does nothing while the one before is still being checked.
  await page.waitForTimeout(150)
  await write('+3')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('listitem')).toHaveCount(1)
  expect(await saved()).toBe(12)
})

test('saves what there was on Enter, and not what is written after it', async ({ page, request }) => {
  const id = await createProduct(request, 'Goma', { quantity: 5 })
  await page.goto(`/#/inventory/product?product=${id}`)
  const quantity = field(page, 'Cantidad')
  await expect(quantity).toHaveValue('5')
  let answer = () => {}
  const isAnswered = new Promise<void>((resolve) => (answer = resolve))
  await page.route('**/api/formulas/price?*', async (route) => {
    await isAnswered
    await route.continue()
  })

  await quantity.fill('')
  await page.keyboard.press('Enter')
  await quantity.fill('8')
  const analysis = page.waitForResponse('**/api/formulas/price?*')
  answer()
  await (await analysis).finished()
  await quantity.fill('85')
  // Enter does nothing until the first one ends.
  await expect(async () => {
    await page.keyboard.press('Enter')
    await expect(page.getByRole('listitem')).toHaveCount(1, { timeout: 500 })
  }).toPass()
  expect(await (await request.get(`/api/products/${id}`)).json()).toMatchObject({ quantity: 85 })
})

test('tells what came in or went out from what was counted', async ({ page, request }) => {
  const id = await createProduct(request, 'Goma', { quantity: 5 })
  // It is not saved, so that it always starts from 5.
  const saved: unknown[] = []
  await page.route(`/api/products/${id}`, async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback()
    saved.push(route.request().postDataJSON().quantity)
    await route.fulfill({ status: 204 })
  })
  const cases = [
    { written: [], quantity: null },
    { written: ['+3'], quantity: { kind: 'move', amount: 3 } },
    { written: ['+3', '-1'], quantity: { kind: 'move', amount: 2 } },
    { written: ['5-2'], quantity: { kind: 'move', amount: -2 } },
    { written: ['+3', '-3'], quantity: null },
    { written: ['12'], quantity: { kind: 'count', amount: 12 } },
    { written: ['12', '+1'], quantity: { kind: 'count', amount: 13 } },
    { written: ['12', '5'], quantity: null },
  ]
  await page.goto('/#/inventory')
  for (const { written } of cases) {
    await page.getByRole('link', { name: /Goma/ }).click()
    for (const text of written) {
      await field(page, 'Cantidad').fill(text)
      await page.keyboard.press('Tab')
    }
    await page.getByRole('button', { name: 'Guardar' }).click()
    await expect(page.getByRole('listitem')).toHaveCount(1)
  }
  expect(saved).toEqual(cases.map(({ quantity }) => quantity))
})

test('a stock below 0 goes up with what comes in, or is counted again', async ({ page, request }) => {
  const id = await createProduct(request, 'Goma', { quantity: 1 })
  await sellProduct(request, id, 4)
  await page.goto('/#/inventory')
  const card = page.getByRole('listitem')
  await expect(card.getByText('x-3')).toBeVisible()

  const quantity = field(page, 'Cantidad')
  const write = async (text: string) => {
    await quantity.fill(text)
    await page.keyboard.press('Tab')
  }
  await card.getByRole('link').click()
  // It is a number, and not the operation that takes out 3.
  await expect(quantity).toHaveValue('−3')
  await write('+1')
  await expect(quantity).toHaveValue('−2')
  await write('-2')
  await expect(quantity).toHaveAccessibleDescription('No puede ser menos de 0')
  await write('+1')
  await page.keyboard.press('Control+Numpad3')
  await expect(card.getByText('x-1')).toBeVisible()

  await card.getByRole('link').click()
  await write('10')
  await write('-11')
  await expect(quantity).toHaveAccessibleDescription('No puede ser menos de 0')
  await write('-2')
  await page.keyboard.press('Control+Numpad3')
  await expect(card.getByText('x8')).toBeVisible()
})

test('a card tells how many there are, what was found and whether it loses money', async ({ page, request }) => {
  await deleteEverything(request)
  await createProduct(request, 'Lápiz lapicera ÑANDÚ', { quantity: 6, costCents: 10_000, formula: '50% + IVA' })
  await createProduct(request, 'Lápiz caro', { costCents: 10_000, formula: '50' })
  await createProduct(request, 'Lápiz a costo', { quantity: 1, costCents: 10_000, formula: 'IVA' })
  await page.goto('/#/inventory')
  const card = (name: string) => page.getByRole('listitem').filter({ hasText: name })
  await expect(card('ÑANDÚ')).toContainText('x6')
  await expect(card('caro')).toContainText('x0')
  await expect(card('costo').getByRole('link')).toHaveAccessibleName(/1 unidad$/)

  await expect(card('ÑANDÚ').getByText('$ 181,50')).not.toHaveClass(/text-(accent|danger)/)
  await expect(card('caro').getByText('$ 50')).toHaveClass(/text-danger/)
  await expect(card('costo').getByText('$ 121')).not.toHaveClass(/text-(accent|danger)/)

  await expect(page.locator('mark')).toHaveCount(0)
  await page.getByRole('searchbox').fill('nandu LAPI')
  await expect(page.getByRole('listitem')).toHaveCount(1)
  await expect(page.locator('mark')).toHaveText(['Lápi', 'lapi', 'ÑANDÚ'])
})

test('a lost answer does not add the product twice', async ({ page, request }) => {
  await page.goto('/#/inventory/product')
  await field(page, 'Código de barras').fill('7790001000019')
  await field(page, 'Nombre').fill('Cuaderno')
  await field(page, 'Costo de compra').fill('1000')
  await field(page, 'Cantidad').fill('5')
  await page.route('/api/products', async (route) => {
    await route.fetch()
    await route.abort()
  }, { times: 1 })
  const save = page.getByRole('button', { name: 'Guardar' })
  await save.click()
  await expect(page.getByRole('alert')).toContainText('Sin respuesta del sistema')

  // What the user corrects meanwhile counts too.
  await field(page, 'Nombre').fill('Cuaderno rayado')
  await save.click()
  await expect(page.getByText('Agregaste Cuaderno rayado.')).toBeVisible()
  const { products } = await (await request.get('/api/products')).json()
  expect(products).toHaveLength(1)
  expect(products[0]).toMatchObject({ name: 'Cuaderno rayado', quantity: 5 })
})
