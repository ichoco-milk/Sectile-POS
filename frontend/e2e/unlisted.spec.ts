import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { createProduct, deleteEverything, fakeInternet } from './backend'
import { pressSlowly, scan } from './keys'

const ALFAJOR = '77900001'

/** At the pace of a person, so that it is not taken for a scan. */
const write = (page: Page, text: string) => page.keyboard.type(text, { delay: 60 })

const items = (page: Page) => page.getByRole('list', { name: 'Productos de la venta' }).getByRole('listitem')
const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })
const textbox = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const productField = (page: Page) => page.getByRole('combobox', { name: 'Producto' })

/** Charges what is being sold, with the exact cash. */
async function charge(page: Page) {
  await page.waitForTimeout(60)
  await page.keyboard.press('Enter')
  await expect(dialog(page, 'Cobrar')).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status').filter({ hasText: 'cobrada' })).toBeVisible()
}

/** Leaves some to be added. */
async function sellUnlisted(request: APIRequestContext, ...names: string[]) {
  for (const name of names) {
    const item = { productId: crypto.randomUUID(), name, quantity: 2, priceCents: 80_000, isUnlisted: true, barcode: '' }
    const response = await request.put(`/api/sales/${crypto.randomUUID()}`, {
      data: { items: [item], payments: [{ method: 'transfer', amountCents: 160_000 }] },
    })
    expect(response.ok()).toBe(true)
  }
}

const pendingNames = async (request: APIRequestContext): Promise<string[]> =>
  (await (await request.get('/api/pending-products')).json()).products.map(({ name }: { name: string }) => name)

test.beforeEach(async ({ page, request }) => {
  page.on('pageerror', (error) => {
    throw error
  })
  await fakeInternet(page, {})
  await deleteEverything(request)
})

test('sells what is not in the inventory without the mouse, and adds it later', async ({ page, request }) => {
  await page.goto('/#/sell')
  await write(page, '3*Pan casero')
  await expect(page.getByRole('option', { name: 'Vender «Pan casero» sin cargarlo' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(textbox(page, 'Nombre')).toHaveValue('Pan casero')
  await expect(textbox(page, 'Cantidad')).toHaveValue('3')
  await expect(textbox(page, 'Precio por unidad')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(textbox(page, 'Precio por unidad')).toHaveAccessibleDescription('Falta completarlo')
  await write(page, '800')
  await page.keyboard.press('Enter')
  await expect(items(page)).toContainText('Sin cargar')
  await expect(items(page)).toContainText('$ 2.400')
  await expect(productField(page)).toBeFocused()
  await expect(productField(page)).toHaveValue('')

  // The button does the same, and the same thing is added only once.
  await page.keyboard.press('F2')
  await expect(textbox(page, 'Nombre')).toBeFocused()
  await write(page, 'pan cásero')
  await page.keyboard.press('Enter')
  await write(page, '900')
  await page.keyboard.press('Enter')
  await expect(items(page)).toHaveCount(2)
  // It stays if the app closes.
  await page.reload()
  await expect(items(page).last()).toContainText('Sin cargar')
  await charge(page)

  await page.goto('/#/inventory')
  const add = page.getByRole('button', { name: 'Nuevo producto (1 pendiente)' })
  await expect(add).toContainText('1')
  await expect(page.getByText('Todavía no hay productos.')).toBeVisible()
  await pressSlowly(page, '+')
  await expect(dialog(page, 'Nuevo producto')).toContainText('4 unidades')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Cargar pendientes (1)' })).toBeVisible()
  await expect(textbox(page, 'Nombre')).toHaveValue('pan cásero')
  await expect(page.getByRole('status').filter({ hasText: 'Ya vendiste 4 unidades, a $ 900.' })).toBeVisible()
  await textbox(page, 'Nombre').fill('Pan casero')
  await textbox(page, 'Cantidad').fill('10')
  await page.getByRole('button', { name: 'Guardar' }).click()

  const product = page.getByRole('main').getByRole('listitem')
  await expect(product).toContainText('Pan casero')
  await expect(product).toContainText('$ 900')
  await expect(product).toContainText('10 unidades')
  await expect(page.getByRole('link', { name: 'Nuevo producto', exact: true })).toBeVisible()
  expect(await pendingNames(request)).toEqual([])
})

test('sells what was scanned and nobody added, and asks for it once', async ({ page }) => {
  await page.goto('/#/sell')
  await expect(productField(page)).toBeFocused()
  await scan(page, ALFAJOR)
  await expect(dialog(page, 'No está en tu inventario')).toBeVisible()
  await pressSlowly(page, '*')
  await expect(textbox(page, 'Nombre')).toBeFocused()
  await write(page, 'Alfajor')
  // One more of the same.
  await scan(page, ALFAJOR)
  await expect(textbox(page, 'Cantidad')).toHaveValue('2')
  await expect(textbox(page, 'Nombre')).toHaveValue('Alfajor')
  await textbox(page, 'Precio por unidad').fill('500')
  // Sooner, Enter would be the second one of a scanner that writes two.
  await page.waitForTimeout(60)
  await page.keyboard.press('Enter')
  await expect(items(page)).toContainText('$ 1.000')
  await scan(page, ALFAJOR)
  await expect(items(page)).toContainText('$ 1.500')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await charge(page)

  // The next customer takes another one, and it is already known.
  await scan(page, ALFAJOR)
  await expect(dialog(page, 'No está en tu inventario')).toBeVisible()
  await pressSlowly(page, '*')
  await expect(textbox(page, 'Nombre')).toHaveValue('Alfajor')
  await expect(textbox(page, 'Precio por unidad')).toHaveValue('500')
  await page.keyboard.press('Enter')
  await charge(page)

  // Scanning it in the inventory adds that one, and not another.
  await page.goto('/#/inventory')
  await expect(page.getByRole('button', { name: 'Nuevo producto (1 pendiente)' })).toBeVisible()
  await scan(page, ALFAJOR)
  await expect(textbox(page, 'Código de barras')).toHaveValue(ALFAJOR)
  await expect(textbox(page, 'Nombre')).toHaveValue('Alfajor')
  await expect(page.getByRole('status').filter({ hasText: 'Ya vendiste 4 unidades' })).toBeVisible()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByText('Agregaste Alfajor. Podés cargar otro.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link', { name: 'Nuevo producto', exact: true })).toBeVisible()
})

test('goes through the pending ones, and can leave some or take them out', async ({ page, request }) => {
  await sellUnlisted(request, 'Pan', 'Vela', 'Bolsa')
  await page.goto('/#/inventory')
  await pressSlowly(page, '+')
  await expect(dialog(page, 'Nuevo producto')).toContainText('Vendiste 3 productos')
  await page.keyboard.press('Enter')
  await expect(textbox(page, 'Nombre')).toHaveValue('Pan')
  await page.keyboard.press('PageDown')
  await expect(textbox(page, 'Nombre')).toHaveValue('Vela')
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(textbox(page, 'Nombre')).toHaveValue('Bolsa')
  await expect(page.getByRole('heading', { name: 'Cargar pendientes (2)' })).toBeVisible()
  await page.getByRole('button', { name: 'No cargarlo' }).click()
  await expect(dialog(page, '¿No cargar Bolsa?')).toBeVisible()
  await page.keyboard.press('Enter')
  // The one that was left for later.
  await expect(textbox(page, 'Nombre')).toHaveValue('Pan')
  expect(await pendingNames(request)).toEqual(['Pan'])

  // What was written is not lost by mistake.
  await textbox(page, 'Nombre').fill('Pan lactal')
  await page.keyboard.press('Escape')
  await expect(dialog(page, '¿Salir sin guardar?')).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('main').getByRole('listitem')).toContainText('Vela')
  await pressSlowly(page, '+')
  await page.getByRole('link', { name: 'Nuevo producto' }).click()
  await expect(page.getByRole('heading', { name: 'Nuevo producto' })).toBeVisible()
  await expect(textbox(page, 'Nombre')).toHaveValue('')
})

test('cancelling leaves what was written, and what there is can still be found', async ({ page, request }) => {
  await createProduct(request, 'Yerba')
  await page.goto('/#/sell')
  await write(page, 'yerva')
  await page.keyboard.press('Enter')
  await expect(textbox(page, 'Nombre')).toHaveValue('yerva')
  await page.keyboard.press('Escape')
  await expect(productField(page)).toHaveValue('yerva')
  await expect(productField(page)).toBeFocused()
  await page.keyboard.press('Backspace')
  await page.keyboard.press('Backspace')
  await expect(page.getByRole('option', { name: 'Yerba' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(items(page)).toContainText('Yerba')
  await expect(items(page)).not.toContainText('Sin cargar')
})
