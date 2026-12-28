import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import type { SalesResponse } from '../src/contract'
import { createProduct, deleteEverything, fakeInternet } from './backend'
import { pressSlowly, scan } from './keys'

// Sales cannot be deleted, so each test takes into account that there may be others.

const YERBA = '7790387000016'
const LAPIZ = '7891360612551'

/** At the pace of a person, so that it is not taken for a scan. */
const write = (page: Page, text: string) => page.keyboard.type(text, { delay: 60 })

/** Presses Enter after a scan. Sooner, it would be the second one of a scanner that writes two. */
async function accept(page: Page) {
  await page.waitForTimeout(60)
  await page.keyboard.press('Enter')
}

/** Opens the dialog that charges. */
async function charge(page: Page) {
  await accept(page)
  await expect(dialog(page, 'Cobrar')).toBeVisible()
}

const field = (page: Page) => page.getByRole('combobox', { name: 'Producto' })
const items = (page: Page) => page.getByRole('list', { name: 'Productos de la venta' }).getByRole('listitem')
const total = (page: Page) => page.getByRole('main').locator('output')
const dialog = (page: Page, name: string) => page.getByRole('dialog', { name })
const charged = (page: Page) => page.getByRole('status').filter({ hasText: 'cobrada' })

async function salesOfToday(request: APIRequestContext): Promise<SalesResponse> {
  return (await request.get('/api/sales')).json()
}

async function quantityOf(request: APIRequestContext, id: string): Promise<number> {
  return (await (await request.get(`/api/products/${id}`)).json()).quantity
}

/** Opens the sale screen of a shop with two products. */
async function startSelling(page: Page, request: APIRequestContext) {
  await deleteEverything(request)
  const yerba = await createProduct(request, 'Yerba', { barcode: YERBA, formula: '4350,50', quantity: 5 })
  const lapiz = await createProduct(request, 'Lápiz', { barcode: LAPIZ, formula: '1000', quantity: 1 })
  await page.goto('/')
  await pressSlowly(page, 'Numpad7')
  await expect(field(page)).toBeFocused()
  return { yerba, lapiz }
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('sells with the scanner and the keyboard, and says the change', async ({ page, request }) => {
  const { yerba, lapiz } = await startSelling(page, request)
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  await scan(page, YERBA)
  await expect(items(page)).toContainText('$ 8.701')
  await write(page, '2*lap')
  await expect(page.getByRole('option')).toContainText('Stock: 1')
  await page.keyboard.press('Enter')
  await expect(items(page)).toHaveCount(2)
  await expect(total(page)).toHaveText('$ 10.701')
  await expect(field(page)).toBeFocused()
  await expect(field(page)).toHaveValue('')

  await charge(page)
  await expect(dialog(page, 'Cobrar')).toContainText('$ 10.700')
  await expect(page.getByRole('textbox', { name: 'Paga con' })).toBeFocused()
  await write(page, '10000')
  await expect(dialog(page, 'Cobrar')).toContainText('Falta $ 700')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('textbox', { name: 'Paga con' })).toHaveAccessibleDescription('No alcanza')
  await page.keyboard.press('Control+a')
  await write(page, '20000')
  await expect(dialog(page, 'Cobrar')).toContainText('Vuelto $ 9.300')
  await page.keyboard.press('Enter')

  await expect(dialog(page, 'Cobrar')).toBeHidden()
  await expect(charged(page)).toContainText(/Venta A-\d{4,} cobrada/)
  await expect(charged(page)).toContainText('$ 9.300')
  await expect(total(page)).toHaveText('$ 0')
  // More were sold than there were: that is what the shop has to know.
  expect([await quantityOf(request, yerba), await quantityOf(request, lapiz)]).toEqual([3, -1])

  // Ready for the next customer.
  await expect(field(page)).toBeFocused()
  await scan(page, LAPIZ)
  await expect(charged(page)).toHaveCount(0)
  await expect(items(page)).toHaveCount(1)
})

test('sells what has a QR of GS1, whether it is in the inventory or not', async ({ page, request }) => {
  const COOKIES = '7790040147720'
  const linkOf = (code: string) => `https://example.com/01/0${code}/10/L-01?17=271231`
  await fakeInternet(page, { [COOKIES]: { name: 'Galletitas', nameSource: 'Carrefour' } })
  await startSelling(page, request)
  await scan(page, linkOf(YERBA))
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  await expect(items(page)).toContainText('$ 8.701')

  await scan(page, linkOf(COOKIES))
  await expect(dialog(page, 'No está en tu inventario')).toContainText(COOKIES)
  await page.getByRole('button', { name: 'Agregar al inventario' }).click()
  await expect(page.getByRole('textbox', { name: 'Nombre' })).toHaveValue('Galletitas')
  await expect(page.getByRole('textbox', { name: 'Código de barras' })).toHaveValue(COOKIES)
})

test('changes what is being sold without the mouse', async ({ page, request }) => {
  await startSelling(page, request)
  await scan(page, YERBA)
  await scan(page, LAPIZ)
  const selected = page.locator('li[aria-current=true]')
  await expect(selected).toContainText('Lápiz')
  await pressSlowly(page, '+', '+', '-')
  await expect(selected).toContainText('$ 2.000')
  await page.keyboard.press('ArrowUp')
  await write(page, '12*')
  await page.keyboard.press('Enter')
  await expect(selected).toContainText('$ 52.206')
  // A second Enter does not charge it, because that one only ends what was written.
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // Without units it goes away.
  await write(page, '0*')
  await page.keyboard.press('Enter')
  await expect(items(page)).toHaveCount(1)
  await expect(selected).toContainText('Lápiz')
  // 3* also counts for the next scan, and only for that one, even if a scanner sends many in a row.
  await write(page, '3*')
  for (const code of [YERBA, LAPIZ, YERBA]) await scan(page, code)
  await expect(items(page).first()).toContainText('$ 3.000')
  await expect(selected).toContainText('$ 17.402')
  await expect(field(page)).toHaveValue('')

  await page.keyboard.press('F9')
  await expect(dialog(page, '¿Vaciar la venta?')).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(items(page)).toHaveCount(0)
  await expect(field(page)).toBeFocused()
})

test('the mouse does the same', async ({ page, request }) => {
  await startSelling(page, request)
  await write(page, 'yer')
  await page.getByRole('option').click()
  await page.getByRole('button', { name: 'Una unidad más de Yerba' }).click()
  await expect(items(page)).toContainText('$ 8.701')
  await page.getByRole('button', { name: 'Una unidad menos de Yerba' }).click()
  await expect(items(page)).toContainText('$ 4.350,50')
  await expect(field(page)).toBeFocused()
  await page.getByRole('button', { name: 'Sacar Yerba' }).click()
  await expect(items(page)).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Cobrar' })).toBeDisabled()
})

test('rounds cash for the customer, and not a transfer', async ({ page, request }) => {
  await startSelling(page, request)
  await page.goto('/#/payments')
  await page.getByText('$ 100', { exact: true }).click()
  await expect(page.getByText('Un total de $ 1.287,65 se cobra $ 1.200.')).toBeVisible()
  await page.goto('/#/sell')
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  await charge(page)
  await expect(dialog(page, 'Cobrar')).toContainText('Redondeo a favor del cliente − $ 50,50')
  await expect(dialog(page, 'Cobrar')).toContainText('A cobrar $ 4.300')

  await page.keyboard.press('Control+9')
  await expect(page.getByRole('radio', { name: 'Transferencia' })).toBeChecked()
  await expect(dialog(page, 'Cobrar')).toContainText('A cobrar $ 4.350,50')
  await expect(page.getByRole('textbox', { name: 'Paga con' })).toHaveCount(0)
  // Out of a field, the digit is enough.
  await pressSlowly(page, 'Numpad3')
  await expect(charged(page)).toContainText('$ 4.350,50')
  await expect(charged(page)).toContainText('Transferencia')

  await page.goto('/#/payments')
  await page.getByText('$ 10', { exact: true }).click()
  await expect(page.getByText('se cobra $ 1.280.')).toBeVisible()
})

test('adds to the inventory what was not there, and goes on selling', async ({ page, request }) => {
  await fakeInternet(page, { '77900001': { name: 'Alfajor', nameSource: 'Carrefour' } })
  await startSelling(page, request)
  await scan(page, YERBA)
  await write(page, '6*')
  await scan(page, '77900001')
  await expect(dialog(page, 'No está en tu inventario')).toContainText('77900001')
  // The next one of the customer does not wait for an answer.
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(2)
  // The same one is asked for once, with all its units.
  await scan(page, '77900001')
  await expect(dialog(page, 'No está en tu inventario')).toBeVisible()
  await page.getByRole('button', { name: 'Agregar al inventario' }).click()

  await expect(page.getByRole('textbox', { name: 'Nombre' })).toHaveValue('Alfajor')
  await expect(page.getByRole('textbox', { name: 'Código de barras' })).toHaveValue('77900001')
  await page.getByRole('textbox', { name: 'Costo de compra' }).fill('500')
  await page.keyboard.press('Enter')

  await expect(items(page)).toHaveCount(3)
  await expect(items(page).last()).toContainText('Alfajor')
  await expect(items(page).last()).toContainText('$ 4.235')
  await expect(field(page)).toBeFocused()
  // Not once more for each time that the page loads.
  await page.reload()
  await expect(items(page)).toHaveCount(3)
  await expect(items(page).last()).toContainText('$ 4.235')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('leaving the form of what was not there goes back to the sale', async ({ page, request }) => {
  await fakeInternet(page, {})
  await startSelling(page, request)
  await scan(page, YERBA)
  await scan(page, 'LAP-1257')
  await expect(page.getByRole('button', { name: 'Agregar al inventario' })).toBeFocused()
  await pressSlowly(page, 'ArrowUp', 'Enter')
  await expect(page.getByRole('textbox', { name: 'Código de barras' })).toHaveValue('LAP-1257')
  await page.keyboard.press('Escape')
  if (await dialog(page, '¿Salir sin guardar?').isVisible()) await page.keyboard.press('Enter')
  await expect(items(page)).toHaveCount(1)
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('asks for the price of what has none', async ({ page, request }) => {
  await startSelling(page, request)
  await createProduct(request, 'Fotocopia', { formula: '0' })
  await createProduct(request, 'Anillado', { barcode: '20000011', formula: '0' })
  await write(page, '3*foto')
  await expect(page.getByRole('option')).toContainText('Sin precio')
  await page.keyboard.press('Enter')
  const price = dialog(page, 'Fotocopia').getByRole('textbox', { name: 'Precio' })
  await expect(price).toBeFocused()
  await write(page, '15')
  // What is scanned meanwhile does not end up in the price, and waits if it has none either.
  await scan(page, '20000011')
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  await expect(price).toHaveValue('15')
  await write(page, '0')
  await page.keyboard.press('Enter')
  await expect(items(page).last()).toContainText('Fotocopia')
  await expect(items(page).last()).toContainText('$ 450')
  const nextPrice = dialog(page, 'Anillado').getByRole('textbox', { name: 'Precio' })
  await expect(nextPrice).toBeFocused()
  await expect(nextPrice).toHaveValue('')
  await page.keyboard.press('Enter')
  await expect(nextPrice).toHaveAccessibleDescription('Falta completarlo')
  await write(page, '800')
  await page.keyboard.press('Enter')
  await expect(items(page).last()).toContainText('$ 800')
  await expect(field(page)).toBeFocused()
})

test('goes on with the sale if a product is scanned while charging', async ({ page, request }) => {
  await startSelling(page, request)
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  await charge(page)
  await expect(page.getByRole('textbox', { name: 'Paga con' })).toBeFocused()
  await scan(page, LAPIZ)
  await expect(dialog(page, 'Cobrar')).toBeHidden()
  await expect(items(page)).toHaveCount(2)
  await expect(field(page)).toBeFocused()
  await charge(page)
  await expect(page.getByRole('textbox', { name: 'Paga con' })).toHaveValue('')
  await expect(dialog(page, 'Cobrar')).toContainText('$ 5.350')
})

test('what is scanned while a sale is being saved is of the next one', async ({ page, request }) => {
  await startSelling(page, request)
  /** Makes the next request wait until what it returns is called. */
  async function hold(end: 'continue' | 'abort') {
    let release = () => {}
    const released = new Promise<void>((resolve) => (release = resolve))
    await page.route('/api/sales/*', async (route) => {
      await released
      await route[end]()
    }, { times: 1 })
    return release
  }

  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(1)
  let release = await hold('abort')
  await charge(page)
  await page.keyboard.press('Enter')
  await scan(page, LAPIZ)
  release()
  await expect(dialog(page, 'Cobrar').getByRole('alert')).toBeVisible()
  await expect(items(page)).toHaveCount(1)

  release = await hold('continue')
  await accept(page)
  await scan(page, LAPIZ)
  release()
  await expect(dialog(page, 'Cobrar')).toBeHidden()
  await expect(items(page)).toHaveCount(1)
  await expect(items(page)).toContainText('Lápiz')
})

test('keeps a sale that was not charged, with the prices of now', async ({ page, request }) => {
  const { lapiz } = await startSelling(page, request)
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(1)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toContainText('Hay una venta sin cobrar')

  await request.put(`/api/products/${lapiz}`, {
    data: { name: 'Lápiz negro', price: { costCents: null, formula: '1200' } },
  })
  // As if the app closed.
  await page.reload()
  await page.getByRole('link', { name: 'Empezar a vender' }).click()
  await expect(page.getByText('Esta venta quedó sin cobrar')).toBeVisible()
  await expect(items(page)).toContainText('Lápiz negro')
  await expect(items(page)).toContainText('Cambió de precio: estaba a $ 1.000')
  await expect(total(page)).toHaveText('$ 1.200')

  await page.keyboard.press('F9')
  await page.keyboard.press('Enter')
  await expect(page.getByText('Esta venta quedó sin cobrar')).toBeHidden()
  await page.reload()
  await expect(items(page)).toHaveCount(0)
})

test('a lost answer does not charge twice', async ({ page, request }) => {
  const { lapiz } = await startSelling(page, request)
  const { saleCount } = await salesOfToday(request)
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(1)
  const loseAnswer = () =>
    page.route('/api/sales/*', async (route) => {
      await route.fetch()
      await route.abort()
    }, { times: 1 })
  await loseAnswer()
  await charge(page)
  await page.keyboard.press('Enter')
  await expect(dialog(page, 'Cobrar').getByRole('alert')).toContainText('Sin respuesta del sistema')
  await page.keyboard.press('Enter')
  await expect(charged(page)).toBeVisible()
  expect((await salesOfToday(request)).saleCount).toBe(saleCount + 1)
  expect(await quantityOf(request, lapiz)).toBe(0)

  // If the user changes the sale instead, the one that was saved is another one.
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(1)
  await loseAnswer()
  await charge(page)
  await page.keyboard.press('Enter')
  await expect(dialog(page, 'Cobrar').getByRole('alert')).toContainText('Sin respuesta del sistema')
  await scan(page, YERBA)
  await expect(items(page)).toHaveCount(2)
  await charge(page)
  await page.keyboard.press('Enter')
  await expect(dialog(page, 'Cobrar').getByRole('alert')).toContainText('Fijate en Ventas')
  await page.keyboard.press('Enter')
  await expect(charged(page)).toBeVisible()
  expect((await salesOfToday(request)).saleCount).toBe(saleCount + 3)
})

test('cancels a sale from the history, and gives back the stock', async ({ page, request }) => {
  const { yerba } = await startSelling(page, request)
  await scan(page, YERBA)
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(2)
  await charge(page)
  await write(page, '6000')
  await page.keyboard.press('Enter')
  await expect(charged(page)).toContainText('$ 650')
  const { saleCount } = await salesOfToday(request)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link', { name: 'Ventas' })).toBeVisible()
  await pressSlowly(page, 'Numpad1')

  const newest = page.getByRole('main').getByRole('listitem').first()
  await expect(newest.getByRole('link')).toBeFocused()
  await expect(newest).toContainText('Yerba y 1 más')
  await expect(newest).toContainText('$ 5.350')
  await expect(page.getByText(saleCount === 1 ? '1 venta' : `${saleCount} ventas`)).toBeVisible()
  await expect(page.getByRole('heading', { level: 2 })).toContainText('Hoy,')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: /^Venta A-/ })).toBeVisible()
  for (const line of ['Redondeo a favor del cliente − $ 0,50', 'Pagó con $ 6.000', 'Vuelto $ 650']) {
    await expect(page.getByRole('main')).toContainText(line)
  }

  await pressSlowly(page, '-')
  await expect(dialog(page, '¿Anular la venta')).toContainText('Devolvele $ 5.350 al cliente')
  await page.keyboard.press('Enter')
  await expect(page.getByText(/^Anulada el/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Anular la venta' })).toHaveCount(0)
  expect(await quantityOf(request, yerba)).toBe(5)

  await page.keyboard.press('Escape')
  await expect(newest.getByRole('link')).toBeFocused()
  await expect(newest).toContainText('Anulada')
  expect((await salesOfToday(request)).saleCount).toBe(saleCount - 1)
})

test('goes through the days with sales, and their pages', async ({ page }) => {
  const day = (day: string, others: Partial<SalesResponse> = {}): SalesResponse => ({
    day,
    previousDay: '',
    nextDay: '',
    saleCount: 0,
    totals: [],
    sales: [],
    page: 1,
    pageCount: 1,
    ...others,
  })
  await page.route('/api/sales?*', (route) => {
    const params = new URL(route.request().url()).searchParams
    const json = {
      '': day('2026-03-02', { previousDay: '2026-02-27' }),
      '2026-02-27': day('2026-02-27', { nextDay: '2026-03-02', page: Number(params.get('page')), pageCount: 2 }),
      '2025-12-24': day('2025-12-24', { nextDay: '2026-02-27' }),
    }[params.get('day') ?? '']
    return route.fulfill({ json })
  })
  await page.goto('/#/sales')
  const title = page.getByRole('heading', { level: 2 })
  await expect(title).toHaveText('lunes, 2 de marzo de 2026')
  await expect(page.getByText('No hay ventas en este día.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Día siguiente' })).toBeDisabled()
  await page.keyboard.press('ArrowLeft')
  await expect(title).toHaveText('viernes, 27 de febrero de 2026')
  await page.keyboard.press('PageDown')
  await expect(page.getByText('Página 2 de 2')).toBeVisible()
  await expect(title).toHaveText('viernes, 27 de febrero de 2026')

  await page.keyboard.press('F3')
  await expect(page.getByLabel('Día', { exact: true })).toBeFocused()
  await page.getByLabel('Día', { exact: true }).fill('2025-12-24')
  await expect(title).toHaveText('miércoles, 24 de diciembre de 2025')
})

test('keeps what it understands of a sale of another version, and says that there was more', async ({ page, request }) => {
  const { yerba, lapiz } = await startSelling(page, request)
  await page.evaluate(
    ([yerba, lapiz]) => {
      const items = [
        { productId: yerba, name: 'Yerba', quantity: 2, priceCents: 435_050 },
        { productId: lapiz, name: 'Lápiz', quantity: { grams: 300 }, priceCents: 100_000, isPriceAsked: false },
      ]
      localStorage.setItem('pos.cart', JSON.stringify({ id: crypto.randomUUID(), startedAt: '2026-12-01T12:00:00Z', items, table: 4 }))
    },
    [yerba, lapiz],
  )
  await page.reload()
  await expect(items(page)).toHaveText([/Yerba/])
  await expect(total(page)).toHaveText('$ 8.701')
  const warning = page.getByRole('alert').filter({ hasText: 'No se pudo recuperar todo lo que tenía la venta' })
  await expect(warning).toBeVisible()

  // It stays until the sale ends, even if the app closes.
  await scan(page, LAPIZ)
  await expect(items(page)).toHaveCount(2)
  await page.reload()
  await expect(items(page)).toHaveCount(2)
  await expect(warning).toBeVisible()
  await charge(page)
  await page.keyboard.press('Enter')
  await expect(charged(page)).toBeVisible()
  await expect(warning).toBeHidden()
})
