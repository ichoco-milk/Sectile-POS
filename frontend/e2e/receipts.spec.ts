import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import type { ReceiptComponent, ReceiptSettingsResponse, SalesResponse } from '../src/contract'
import { createProduct, deleteEverything } from './backend'
import { pressSlowly } from './keys'

const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')

const receipt = (page: Page) => page.getByRole('article', { name: 'Ticket' })
const rows = (page: Page) => page.getByRole('list', { name: 'Componentes' }).getByRole('listitem')
/** Opens a component of the list, or closes it. */
const row = (page: Page, name: string) => rows(page).getByRole('button', { name: new RegExp(`^${name}`) })
/** Adds one to the design. */
const add = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).last().click()
const save = (page: Page) => page.getByRole('button', { name: 'Guardar', exact: true })
const isSaved = (page: Page) => expect(page.getByText('Sin guardar', { exact: true })).toHaveCount(0)

const typesOf = (page: Page) =>
  receipt(page)
    .locator('[data-component]')
    .evaluateAll((list) => list.map((component) => (component as HTMLElement).dataset.component))

const SIMPLE = ['title', 'sale', 'line', 'text', 'items', 'line', 'total', 'line', 'notice']

const component = (type: string, options: ReceiptComponent['options'] = {}): ReceiptComponent => ({
  id: crypto.randomUUID(),
  type,
  options,
})

const saveDesign = (request: APIRequestContext, components: ReceiptComponent[]) =>
  request.put('/api/receipts/settings', { data: { design: { paperWidthMm: 80, textSize: 'medium', components }, images: {} } })

/** Leaves the design as in a new shop. */
const startAgain = (request: APIRequestContext) =>
  saveDesign(
    request,
    SIMPLE.map((type) => component(type, type === 'text' ? { text: 'Productos vendidos:', weight: 'bold', align: 'left' } : {})),
  )

/** Charges $ 2.260 in cash, with $ 3.000, and returns the ID of the sale. */
async function sell(request: APIRequestContext): Promise<string> {
  const productId = await createProduct(request, 'Ejemplo', { formula: '360', quantity: 9 })
  const id = crypto.randomUUID()
  await request.put(`/api/sales/${id}`, {
    data: {
      items: [
        { productId, name: 'Ejemplo', quantity: 1, priceCents: 36_000 },
        { productId, name: 'Ejemplo 2', quantity: 5, priceCents: 38_000 },
      ],
      payments: [{ method: 'cash', amountCents: 226_000, receivedCents: 300_000 }],
    },
  })
  return id
}

test.beforeEach(async ({ page, request }) => {
  page.on('pageerror', (error) => {
    throw error
  })
  await deleteEverything(request)
  await startAgain(request)
})

test.afterAll(({ request }) => startAgain(request))

test('charging leads to the receipt, and invoices nothing', async ({ page, request }) => {
  await createProduct(request, 'Yerba', { formula: '1000', quantity: 5 })
  const asked: string[] = []
  page.on('request', (sent) => {
    if (sent.method() === 'POST' && sent.url().includes('invoices')) asked.push(sent.url())
  })
  await page.route('**/api/invoices/overview', (route) =>
    route.fulfill({
      json: { isReady: true, isTest: false, pendingCount: 0, pendingSince: null, toCheckCount: 0, certificateEndsAt: null, problem: null },
    }),
  )
  await page.goto('/#/sell')
  await page.keyboard.type('yer', { delay: 60 })
  await page.getByRole('option').click()
  await page.getByRole('button', { name: 'Cobrar' }).click()
  await page.waitForTimeout(60)
  await page.keyboard.press('Enter')
  const charged = page.getByRole('status').filter({ hasText: 'cobrada' })
  await expect(charged).toBeVisible()
  await expect(page.getByRole('link', { name: 'Ticket de ARCA' })).toBeVisible()

  await pressSlowly(page, '*')
  await expect(receipt(page)).toContainText('1x Yerba: $ 1.000 c/u')
  await expect(page.getByText('Falta el nombre de tu negocio')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Vender' })).toBeVisible()
  expect(asked).toEqual([])
})

test('shows the receipt of a sale, and prints only that', async ({ page, request }) => {
  const id = await sell(request)
  await page.goto(`/#/sales/sale?sale=${id}`)
  await page.getByRole('link', { name: 'Ticket para el cliente' }).click()
  for (const text of [
    /Venta A-\d{4,}/,
    /\d\d\/\d\d\/\d{4} \d\d:\d\d/,
    'Productos vendidos:',
    '1x Ejemplo: $ 360 c/u',
    '5x Ejemplo 2: $ 380 c/u',
    '$ 1.900',
    /Total\s*\$ 2\.260/,
    /Efectivo\s*\$ 3\.000/,
    /Vuelto\s*\$ 740/,
    'Documento no válido como factura',
  ]) {
    await expect(receipt(page)).toContainText(text)
  }
  await page.evaluate(() => (window.print = () => (document.body.dataset.printed = 'yes')))
  await pressSlowly(page, '*')
  await expect(page.locator('body')).toHaveAttribute('data-printed', 'yes')
  await page.emulateMedia({ media: 'print' })
  await expect(receipt(page)).toBeVisible()
  await expect(page.getByRole('banner')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Imprimir' })).toBeHidden()
  await page.emulateMedia({ media: 'screen' })

  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: /^Venta / })).toBeVisible()
  await request.post(`/api/sales/${id}/cancel`)
  await page.goto(`/#/sales/receipt?sale=${id}`)
  await expect(receipt(page)).toContainText('Venta anulada')
})

test('designs the receipt with components while seeing it', async ({ page, request }) => {
  const id = await sell(request)
  await page.goto('/#/settings')
  await pressSlowly(page, 'Numpad5')
  await expect(receipt(page)).toContainText('Mi negocio')
  expect(await typesOf(page)).toEqual(SIMPLE)

  await page.getByRole('textbox', { name: 'Texto' }).fill('Kiosco Ñandú')
  await expect(receipt(page)).toContainText('Kiosco Ñandú')
  await expect(receipt(page)).not.toContainText('Mi negocio')
  // It goes under the one that is open.
  await add(page, 'Texto')
  expect((await typesOf(page)).slice(0, 3)).toEqual(['title', 'text', 'sale'])
  await page.getByRole('textbox', { name: 'Texto' }).fill('San Martín 1234')
  await page.getByRole('button', { name: 'Duplicar' }).click()
  await page.getByRole('textbox', { name: 'Texto' }).fill('@kiosco')
  await expect(receipt(page)).toContainText('San Martín 1234')
  await expect(receipt(page)).toContainText('@kiosco')

  await add(page, 'Imagen')
  await page.locator('input[type=file]').setInputFiles({ name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from('nada') })
  await expect(page.getByRole('alert')).toContainText('No pudimos abrir esa imagen')
  await page.locator('input[type=file]').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG })
  await expect(receipt(page).getByRole('img', { name: 'Imagen del negocio' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await row(page, 'Imagen').click()

  // With the mouse, and then with the keyboard.
  const handle = rows(page).filter({ hasText: 'Imagen' }).locator('[data-handle]')
  await handle.scrollIntoViewIfNeeded()
  const from = (await handle.boundingBox())!
  const to = (await rows(page).first().boundingBox())!
  await page.mouse.move(from.x + 5, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(to.x + 10, to.y + 20, { steps: 12 })
  await page.mouse.up()
  expect((await typesOf(page)).slice(0, 5)).toEqual(['image', 'title', 'text', 'text', 'sale'])
  // It was dropped, so the mouse takes nothing else.
  await page.mouse.move(from.x + 5, from.y + from.height / 2, { steps: 5 })
  const down = page.getByRole('button', { name: 'Bajar Imagen' })
  await down.focus()
  await page.keyboard.press('Enter')
  await expect(down).toBeFocused()
  expect((await typesOf(page)).slice(0, 5)).toEqual(['title', 'image', 'text', 'text', 'sale'])

  await row(page, 'Número y fecha').click()
  await page.getByRole('button', { name: 'Borrar' }).click()
  expect(await typesOf(page)).not.toContain('sale')
  for (const name of ['Productos', 'Total y pago', 'Aviso']) {
    await row(page, name).click()
    await expect(page.getByRole('button', { name: 'Borrar' })).toHaveCount(0)
  }
  await row(page, 'Productos').click()
  await page.getByText('En dos', { exact: true }).click()
  await expect(receipt(page)).toContainText('5 x $ 380')

  await save(page).click()
  await isSaved(page)
  const types = await typesOf(page)
  await page.goto(`/#/sales/receipt?sale=${id}`)
  await expect(receipt(page)).toContainText('5 x $ 380')
  await expect(receipt(page).getByRole('img', { name: 'Imagen del negocio' })).toBeVisible()
  expect(await typesOf(page)).toEqual(types)
})

test('the notice can say something else, but not nothing', async ({ page, request }) => {
  const id = await sell(request)
  await page.goto('/#/settings/receipt')
  // The receipt leads to what makes it.
  await receipt(page).getByText('Documento no válido como factura').click()
  await expect(row(page, 'Aviso')).toBeFocused()
  const text = page.getByRole('textbox', { name: 'Texto' })
  await expect(text).toHaveValue('Documento no válido como factura')
  await text.fill(' ')
  await row(page, 'Aviso').click()
  await expect(text).toHaveCount(0)
  await save(page).click()
  await expect(text).toBeFocused()
  await expect(text).toHaveAccessibleDescription('Escribí el aviso. El ticket no puede ir sin uno.')
  await text.fill('Comprobante sin valor fiscal')
  await save(page).click()
  await isSaved(page)

  await page.goto(`/#/sales/receipt?sale=${id}`)
  await expect(receipt(page)).toContainText('Comprobante sin valor fiscal')
  await expect(receipt(page)).not.toContainText('Documento no válido')
})

test('starts from a design that is ready, and asks before losing what was made', async ({ page }) => {
  await page.goto('/#/settings/receipt')
  await page.getByText('58 mm', { exact: true }).click()
  await page.getByRole('textbox', { name: 'Texto' }).fill('Kiosco')
  await row(page, 'Aviso').click()
  await page.getByRole('textbox', { name: 'Texto' }).fill('Sin valor fiscal')

  // Until here there is nothing that a preset does not keep.
  await page.getByRole('button', { name: 'Compacto' }).click()
  expect(await typesOf(page)).toEqual(['title', 'sale', 'items', 'total', 'notice'])
  // There is no logo yet, so it asks for one.
  await page.getByRole('button', { name: 'Con logo' }).click()
  await expect(page.getByRole('button', { name: 'Elegir imagen' })).toBeVisible()
  await expect(receipt(page)).toContainText('5 x $ 380')

  await add(page, 'Espacio')
  await page.getByRole('button', { name: 'Simple' }).click()
  const question = page.getByRole('dialog', { name: '¿Cambiar el diseño?' })
  await question.getByRole('button', { name: 'Cancelar' }).click()
  expect(await typesOf(page)).toContain('space')
  await page.getByRole('button', { name: 'Simple' }).click()
  await question.getByRole('button', { name: 'Cambiar', exact: true }).click()
  await expect(question).toBeHidden()
  expect(await typesOf(page)).toEqual(SIMPLE)
  await expect(receipt(page)).toContainText('Kiosco')
  await expect(receipt(page)).toContainText('Sin valor fiscal')
  await expect(page.getByRole('radio', { name: '58 mm' })).toBeChecked()

  await page.getByText('Venta larga', { exact: true }).click()
  await expect(receipt(page)).toContainText('Redondeo a favor del cliente')
  expect(await receipt(page).evaluate((paper) => paper.scrollWidth - paper.clientWidth)).toBe(0)
})

test('keeps what a newer version added, and shows the rest', async ({ page, request }) => {
  const id = await sell(request)
  const newer = component('of_tomorrow', { list: [1, 2] })
  const title = component('title', { text: 'Kiosco', size: 'gigantic', of_tomorrow: true })
  await saveDesign(request, [title, newer, component('items'), component('total'), component('notice')])
  await page.goto(`/#/sales/receipt?sale=${id}`)
  await expect(receipt(page)).toContainText('Documento no válido como factura')
  expect(await typesOf(page)).toEqual(['title', 'items', 'total', 'notice'])

  await page.goto('/#/settings/receipt')
  await row(page, 'Componente nuevo').click()
  await expect(page.getByText('Lo agregó otra PC con una versión más nueva')).toBeVisible()
  await row(page, 'Título').click()
  await page.getByRole('textbox', { name: 'Texto' }).fill('Kiosco Ñandú')
  await save(page).click()
  await isSaved(page)
  const { design }: ReceiptSettingsResponse = await (await request.get('/api/receipts/settings')).json()
  expect(design!.components[1]).toEqual(newer)
  expect(design!.components[0].options).toEqual({ ...title.options, text: 'Kiosco Ñandú' })
})

test('a design that lacks what every receipt needs gets it', async ({ page, request }) => {
  const id = await sell(request)
  await page.route('**/api/receipts/settings', (route) =>
    route.fulfill({
      json: { design: { paperWidthMm: 80, textSize: 'medium', components: [{ id: 'a', type: 'total', options: null }] }, images: {} },
    }),
  )
  await page.goto(`/#/sales/receipt?sale=${id}`)
  await expect(receipt(page)).toContainText('Documento no válido como factura')
  await expect(receipt(page)).toContainText('5x Ejemplo 2')
})

test('the paper is as wide as that of the printer', async ({ page }) => {
  await page.goto('/#/settings/receipt')
  const widthOf = async () => Math.round(((await receipt(page).boundingBox())!.width * 25.4) / 96)
  expect(await widthOf()).toBe(80)
  await page.getByText('58 mm', { exact: true }).click()
  expect(await widthOf()).toBe(58)
  await page.getByText('Otro', { exact: true }).click()
  const width = page.getByRole('textbox', { name: 'Ancho en milímetros' })
  await width.fill('300')
  await expect(width).toHaveAccessibleDescription('Escribí un número entre 40 y 120')
  await save(page).click()
  await expect(width).toBeFocused()
  await width.fill('76')
  expect(await widthOf()).toBe(76)
  await save(page).click()
  await isSaved(page)
  await page.reload()
  await expect(width).toHaveValue('76')
  expect(await widthOf()).toBe(76)
})

test('asks before losing what was changed', async ({ page }) => {
  await page.goto('/#/settings/receipt')
  await page.getByRole('textbox', { name: 'Texto' }).fill('Kiosco')
  await page.keyboard.press('Escape')
  const question = page.getByRole('dialog', { name: '¿Salir sin guardar?' })
  await question.getByRole('button', { name: 'Cancelar' }).click()
  await expect(receipt(page)).toContainText('Kiosco')
  await page.keyboard.press('Escape')
  await question.getByRole('button', { name: 'Salir' }).click()
  await expect(page.getByRole('heading', { name: 'Configuración' })).toBeVisible()
})

test('says which sales have no invoice', async ({ page, request }) => {
  const id = await sell(request)
  await page.route('**/api/sales?*', async (route) => {
    const response = await route.fetch()
    const day: SalesResponse = await response.json()
    await route.fulfill({ json: { ...day, sales: day.sales.map((sale) => ({ ...sale, lacksInvoice: sale.id === id })) } })
  })
  await page.goto('/#/sales')
  await expect(page.getByText('Sin facturar')).toHaveCount(1)
})
