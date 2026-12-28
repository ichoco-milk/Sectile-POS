import { expect, test, type Page } from '@playwright/test'
import { createProduct, deleteEverything, fakeInternet } from './backend'
import { scan } from './keys'

// What can be done with only the numpad, as on a PC whose keyboard is far away.

const YERBA = '7790387000016'

const NAMES: Record<string, string> = { '/': 'Divide', '*': 'Multiply', '-': 'Subtract', '+': 'Add', '\n': 'Enter' }
const CODES: Record<string, number> = { '/': 111, '*': 106, '-': 109, '+': 107, '\n': 13 }

/** Presses keys of the numpad with Num Lock on, at the pace of a person. Those of Playwright have it off. */
async function numpad(page: Page, keys: string) {
  const session = await page.context().newCDPSession(page)
  for (const text of keys) {
    const isEnter = text === '\n'
    const event = {
      key: isEnter ? 'Enter' : text,
      code: `Numpad${NAMES[text] ?? text}`,
      windowsVirtualKeyCode: CODES[text] ?? 96 + Number(text),
      isKeypad: true,
    }
    await session.send('Input.dispatchKeyEvent', { ...event, type: 'keyDown', text: isEnter ? '\r' : text })
    await session.send('Input.dispatchKeyEvent', { ...event, type: 'keyUp' })
    await page.waitForTimeout(80)
  }
  await session.detach()
}

const heading = (page: Page, name: string) => page.getByRole('heading', { name, exact: true })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const search = (page: Page) => page.getByRole('combobox', { name: 'Producto' })
const cart = (page: Page) => page.getByRole('list', { name: 'Productos de la venta' }).getByRole('listitem')
const charging = (page: Page) => page.getByRole('dialog', { name: 'Cobrar' })
const charged = (page: Page) => page.getByRole('status').filter({ hasText: 'cobrada' })

test.beforeEach(async ({ page, request }) => {
  page.on('pageerror', (error) => {
    throw error
  })
  await deleteEverything(request)
})

test('a scan in the home screen starts the sale, which is charged with the numpad', async ({ page, request }) => {
  await createProduct(request, 'Yerba', { barcode: YERBA, formula: '4350,50', quantity: 5 })
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
  await scan(page, YERBA)
  await expect(cart(page)).toHaveCount(1)
  // Coming back to the page does not add it again.
  await page.reload()
  await expect(cart(page)).toHaveCount(1)
  await expect(cart(page)).toContainText('$ 4.350,50')

  await numpad(page, '\n')
  await expect(field(page, 'Paga con')).toBeFocused()
  await numpad(page, '5+')
  await expect(field(page, 'Paga con')).toHaveValue('5000')
  // Not to the transfer and back: what was written stays while it is not used.
  await numpad(page, '*')
  await expect(page.getByRole('radio', { name: 'Transferencia' })).toBeChecked()
  await numpad(page, '*')
  await expect(page.getByRole('radio', { name: 'Efectivo' })).toBeChecked()
  await expect(field(page, 'Paga con')).toBeFocused()
  await expect(charging(page)).toContainText('Vuelto $ 650')

  await numpad(page, '/')
  await expect(charging(page)).toBeHidden()
  await numpad(page, '\n*\n')
  await expect(charged(page)).toContainText('Transferencia')
  await expect(search(page)).toBeFocused()

  // What is done with the sale, and then back to the home screen.
  await numpad(page, '*')
  await expect(heading(page, 'Ticket')).toBeVisible()
  await numpad(page, '/')
  await expect(search(page)).toBeFocused()
  await numpad(page, '/')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
})

test('/ clears what is being written before it goes back, and * still says how many', async ({ page, request }) => {
  await createProduct(request, 'Yerba', { barcode: YERBA })
  await page.goto('/#/sell')
  await numpad(page, '3*')
  await expect(search(page)).toHaveValue('3*')
  await numpad(page, '/')
  await expect(search(page)).toHaveValue('')
  await expect(heading(page, 'Vender')).toBeVisible()
  await numpad(page, '3*')
  await scan(page, YERBA)
  await expect(cart(page)).toContainText('$ 3.000')

  // That of the letters is a part of the text.
  await page.keyboard.type('1/2', { delay: 60 })
  await expect(search(page)).toHaveValue('1/2')
})

test('the arrows of the numpad move in a form and in the sale without Num Lock', async ({ page, request }) => {
  for (const name of ['Goma', 'Yerba']) await createProduct(request, name)
  await page.goto('/#/inventory/product')
  await expect(field(page, 'Código de barras')).toBeFocused()
  await page.keyboard.press('Numpad2')
  await expect(field(page, 'Costo de compra')).toBeFocused()
  await page.keyboard.press('Numpad4')
  await expect(field(page, 'Nombre')).toBeFocused()

  await page.goto('/#/sell')
  for (const name of ['Goma', 'Yerba']) {
    await search(page).pressSequentially(name, { delay: 60 })
    await page.keyboard.press('Enter')
  }
  await expect(cart(page)).toHaveCount(2)
  await expect(cart(page).last()).toHaveAttribute('aria-current', 'true')
  await page.keyboard.press('Numpad8')
  await expect(cart(page).first()).toHaveAttribute('aria-current', 'true')
})

test('adds units to a product from the inventory', async ({ page, request }) => {
  const id = await createProduct(request, 'Yerba', { quantity: 5 })
  const quantity = async () => (await (await request.get(`/api/products/${id}`)).json()).quantity
  const card = page.getByRole('listitem')
  const dialog = page.getByRole('dialog', { name: 'Yerba' })
  await page.goto('/#/inventory')
  await expect(card).toContainText('x5')

  await numpad(page, '*')
  await expect(dialog).toContainText('Ahora hay 5 unidades.')
  await numpad(page, '\n')
  await expect(field(page, 'Cuántas entran')).toHaveAccessibleDescription('Falta completarla')
  await numpad(page, '12\n')
  await expect(dialog).toBeHidden()
  await expect(card).toContainText('x17')
  await expect(card.getByRole('link')).toBeFocused()

  await numpad(page, '*')
  await expect(dialog).toContainText('Ahora hay 17 unidades.')
  await numpad(page, '-20\n')
  await expect(field(page, 'Cuántas entran')).toHaveAccessibleDescription('No puede ser menos de 0')
  await page.keyboard.press('Control+a')
  await numpad(page, '-2\n')
  await expect(dialog).toBeHidden()
  expect(await quantity()).toBe(15)

  await numpad(page, '*9/')
  await expect(dialog).toBeHidden()
  await expect(heading(page, 'Inventario')).toBeVisible()
  expect(await quantity()).toBe(15)
})

test('adds many products in a row', async ({ page, request }) => {
  const codes = [YERBA, '7891360612551']
  await fakeInternet(page, {
    [codes[0]]: { name: 'Yerba', nameSource: 'Día' },
    [codes[1]]: { name: 'Lapicera', nameSource: 'Día' },
  })
  await page.goto('/#/inventory')
  await expect(page.getByText('Todavía no hay productos.')).toBeVisible()
  await scan(page, codes[0])
  await expect(field(page, 'Costo de compra')).toBeFocused()
  await numpad(page, '3+\n12\n')
  await expect(page.getByText('Agregaste Yerba.')).toBeVisible()
  await expect(field(page, 'Código de barras')).toBeFocused()
  await expect(field(page, 'Código de barras')).toHaveValue('')
  await scan(page, codes[1])
  await expect(field(page, 'Costo de compra')).toBeFocused()
  await numpad(page, '450\n\n')
  await expect(page.getByText('Agregaste Lapicera.')).toBeVisible()
  await numpad(page, '/')

  await expect(page.getByRole('listitem')).toHaveCount(2)
  const { products } = await (await request.get('/api/products')).json()
  expect(products.map(({ name, costCents, quantity }: Record<string, unknown>) => [name, costCents, quantity])).toEqual([
    ['Lapicera', 45_000, 0],
    ['Yerba', 300_000, 12],
  ])
})

test('0 opens what the home screen warns about', async ({ page }) => {
  // Another test may have chosen a folder for the copies.
  await page.route('/api/backup', (route) =>
    route.fulfill({
      json: { folder: '', lastAt: null, pendingChanges: 1, isRunning: false, error: null, isSameDisk: false, isDamaged: false },
    }),
  )
  await page.goto('/')
  await expect(page.getByText('Tus datos no tienen copia de seguridad')).toBeVisible()
  await numpad(page, '0')
  await expect(heading(page, 'Copia de seguridad')).toBeVisible()
})

test('the link of a QR does not go back nor charge with its / and *', async ({ page }) => {
  await page.goto('/#/sell')
  await expect(search(page)).toBeFocused()
  // Some scanners write as a numpad.
  await page.evaluate(() => {
    const input = document.activeElement!
    for (const [key, code] of [['a', 'KeyA'], ['/', 'NumpadDivide'], ['*', 'NumpadMultiply'], ['b', 'KeyB']]) {
      input.dispatchEvent(new KeyboardEvent('keydown', { key, code, bubbles: true, cancelable: true }))
    }
  })
  await page.waitForTimeout(150)
  await expect(heading(page, 'Vender')).toBeVisible()
})

test('follows the theme of Windows until the user chooses one', async ({ page }) => {
  const theme = page.getByRole('button', { name: 'Tema' })
  const background = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/#/settings')
  await expect(theme).toContainText('Automático: oscuro')
  const dark = await background()
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(theme).toContainText('Automático: claro')
  expect(await background()).not.toBe(dark)

  await theme.click()
  await expect(theme).toHaveText(/Oscuro$/)
  await theme.click()
  await expect(theme).toHaveText(/Claro$/)
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(theme).toHaveText(/Claro$/)
  await theme.click()
  await theme.click()
  await expect(theme).toContainText('Automático: oscuro')
})
