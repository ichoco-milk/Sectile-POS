import { expect, test, type Page } from '@playwright/test'
import { createProduct, createVariable, deleteEverything } from './backend'
import { pressSlowly, scan } from './keys'

const heading = (page: Page, name: string) => page.getByRole('heading', { name, exact: true })

const selected = (page: Page) => page.getByRole('listitem').locator('[aria-current=true]')

// A key shared by two buttons of a screen is an uncaught error.
test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('places the options of a menu like the numpad', async ({ page }) => {
  await page.setViewportSize({ width: 480, height: 700 })
  await page.goto('/')
  const box = async (name: string) => (await page.getByText(name, { exact: true }).locator('..').boundingBox())!
  const [sell, invoices, payments, devices, inventory, settings] = await Promise.all(
    ['Empezar a vender', 'Facturación', 'Métodos de pago', 'Equipos', 'Inventario', 'Configuración'].map(box),
  )

  expect(sell.y).toBeLessThan(payments.y)
  expect(sell.width).toBeGreaterThan(payments.width * 2)
  expect([invoices.x, invoices.y]).toEqual([inventory.x, sell.y])
  expect([devices.y, inventory.y]).toEqual([payments.y, payments.y])
  expect(payments.x).toBeLessThan(devices.x)
  expect(devices.x).toBeLessThan(inventory.x)
  expect(settings.x).toBe(inventory.x)
  expect(settings.y).toBeGreaterThan(inventory.y)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(480)
})

test('moves through the app with the numpad', async ({ page }) => {
  await page.goto('/')
  await page.keyboard.press('Numpad3')
  await expect(heading(page, 'Configuración')).toBeVisible()

  await page.keyboard.press('Numpad8')
  await expect(page.getByRole('button', { name: 'Tema' })).toContainText('Oscuro')

  // The top row works too, for laptops.
  await page.keyboard.press('Digit9')
  await page.keyboard.press('Digit1')
  await expect(heading(page, 'Logs')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(heading(page, 'Configuración')).toBeVisible()
  await page.keyboard.press('Numpad0')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
})

test('moves between the options of a menu with the arrows', async ({ page }) => {
  await page.goto('/')
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('link', { name: 'Métodos de pago' })).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('link', { name: 'Equipos' })).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('link', { name: 'Inventario' })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowLeft')
  await expect(page.getByRole('link', { name: 'Variables' })).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('Enter')
  await expect(heading(page, 'Configuración')).toBeVisible()
})

test('manages the inventory from the numpad', async ({ page, request }) => {
  await deleteEverything(request)
  for (let i = 1; i <= 9; i++) await createProduct(request, `Goma ${i}`)
  await page.goto('/')
  await page.keyboard.press('Numpad6')
  await expect(page.getByRole('listitem')).toHaveCount(9)
  const names = await page.getByRole('listitem').getByTitle(/^Goma/).allInnerTexts()

  // The newest one starts selected, and 6 is the arrow to the right.
  await expect(selected(page)).toContainText(names[0])
  await page.keyboard.press('Numpad6')
  await expect(selected(page)).toContainText(names[1])
  const { x, y } = (await selected(page).boundingBox())!
  await page.keyboard.press('Numpad2')
  await expect.poll(async () => (await selected(page).boundingBox())!.y).toBeGreaterThan(y)
  expect((await selected(page).boundingBox())!.x).toBe(x)
  await page.keyboard.press('ArrowUp')
  await expect(selected(page)).toContainText(names[1])

  await page.keyboard.press('NumpadSubtract')
  await expect(page.getByRole('dialog')).toContainText(names[1])
  await page.keyboard.press('Enter')
  await expect(page.getByRole('listitem')).toHaveCount(8)
  // The next product takes the place of the deleted one, and stays ready.
  await expect(selected(page)).toContainText(names[2])
  await expect(selected(page)).toBeFocused()
})

test('changes page with 9 and 3', async ({ page, request }) => {
  await deleteEverything(request)
  for (let i = 0; i < 25; i++) await createProduct(request, 'Goma')
  await page.goto('/#/inventory')
  await expect(page.getByText('Página 1 de 2')).toBeVisible()
  await page.keyboard.press('Numpad3')
  await expect(page.getByText('Página 2 de 2')).toBeVisible()
  await page.keyboard.press('Numpad9')
  await expect(page.getByText('Página 1 de 2')).toBeVisible()
})

for (const key of ['Escape', 'Numpad0']) {
  test(`${key} cancels a dialog without leaving the screen`, async ({ page, request }) => {
    await deleteEverything(request)
    await createProduct(request, 'Goma')
    await page.goto('/#/inventory')
    await expect(page.getByRole('listitem')).toHaveCount(1)
    await page.keyboard.press('NumpadSubtract')
    await expect(page.getByRole('dialog')).toBeVisible()

    await page.keyboard.press('NumpadAdd') // Blocked: it belongs to the screen behind.
    await page.keyboard.press(key)
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(heading(page, 'Inventario')).toBeVisible()
    await expect(page.getByRole('listitem')).toHaveCount(1)

    await page.keyboard.press(key)
    await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
  })
}

test('a held Enter does not open a dialog and accept it', async ({ page }) => {
  await page.goto('/#/settings/logs')
  await page.getByRole('button', { name: 'Limpiar' }).focus()
  await page.keyboard.down('Enter')
  await page.keyboard.down('Enter')
  await page.keyboard.down('Enter')
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.up('Enter')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(page.getByRole('listitem')).toHaveText(/logs cleared/)
})

test('0 never leaves a form, and Escape closes its list first', async ({ page, request }) => {
  await deleteEverything(request)
  await page.goto('/#/inventory/product')
  await page.getByRole('button', { name: 'Elegir foto' }).focus()
  await page.keyboard.press('Numpad0')
  await page.getByRole('combobox').focus()
  await page.keyboard.type(' + i')
  await expect(page.getByRole('option')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('option')).toBeHidden()
  await expect(heading(page, 'Nuevo producto')).toBeVisible()
  // It asks first, because of what was written.
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: '¿Salir sin guardar?' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(heading(page, 'Inventario')).toBeVisible()
})

test('a scanner used out of a field does nothing', async ({ page, request }) => {
  await deleteEverything(request)
  await createVariable(request, 'GANANCIA', '40%')
  await page.goto('/#/variables')
  const items = page.getByRole('listitem')
  await expect(items).toHaveCount(2)
  await expect(items.first().getByRole('button')).toBeFocused()

  // The - of the first would ask to delete, and its Enter accept. The 0 of the other leaves.
  for (const code of ['LAP-1257', '7790040147720']) {
    await scan(page, code)
    // Longer than what a character waits for the next one.
    await page.waitForTimeout(150)
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(heading(page, 'Variables')).toBeVisible()
    await expect(items).toHaveCount(2)
  }

  // By hand, the same keys work as always.
  await pressSlowly(page, 'NumpadSubtract', 'Enter')
  await expect(items).toHaveCount(1)
})

test('a held key acts once', async ({ page }) => {
  await page.goto('/#/settings')
  await page.keyboard.down('Numpad8')
  await page.keyboard.down('Numpad8')
  await page.keyboard.down('Numpad8')
  await page.keyboard.up('Numpad8')
  await expect(page.getByRole('button', { name: 'Tema' })).toContainText('Oscuro')
})

test('a field keeps the keys that it uses', async ({ page }) => {
  await page.goto('/')
  await page.evaluate(() => {
    const field = document.createElement('input')
    document.body.append(field)
    field.focus()
  })
  await page.keyboard.type('yerba +63-0')
  await expect(page.getByRole('textbox')).toHaveValue('yerba +63-0')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
})

test('F1 lists the shortcuts of the screen', async ({ page }) => {
  await page.goto('/#/settings/logs')
  await page.keyboard.press('F1')
  const dialog = page.getByRole('dialog', { name: 'Atajos de esta pantalla' })
  await expect(dialog.getByRole('definition')).toHaveText([
    'Volver',
    'Actualizar',
    'Copiar',
    'Limpiar',
    'Atajos',
    'Todo',
    'Frontend',
    'Backend',
    'Solo errores',
    'Moverse',
  ])
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(heading(page, 'Logs')).toBeVisible()
})

test('a form moves with the arrows as the screen shows', async ({ page, request }) => {
  await deleteEverything(request)
  await page.goto('/#/inventory/product')
  const field = (name: string) => page.getByRole('textbox', { name, exact: true })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const price = page.getByRole('combobox')
  await expect(field('Código de barras')).toBeFocused()
  for (const [key, control] of [
    ['ArrowDown', field('Costo de compra')],
    ['ArrowRight', price],
    ['ArrowDown', button('Guardar')],
    ['ArrowDown', button('Guardar')],
    ['ArrowLeft', field('Cantidad')],
    ['ArrowUp', field('Costo de compra')],
    ['ArrowLeft', field('Nombre')],
    ['ArrowDown', button('Elegir foto')],
    ['ArrowDown', button('Cámara')],
    ['ArrowRight', field('Cantidad')],
    ['ArrowUp', field('Costo de compra')],
    ['ArrowUp', field('Código de barras')],
    ['ArrowLeft', field('Nombre')],
  ] as const) {
    await page.keyboard.press(key)
    await expect(control).toBeFocused()
  }

  // Within a text, left and right move the cursor.
  await page.keyboard.type('ab')
  await page.keyboard.press('ArrowLeft')
  await page.keyboard.press('ArrowRight')
  await expect(field('Nombre')).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(field('Código de barras')).toBeFocused()

  // While the list of a field is open, up and down choose from it.
  await price.focus()
  await page.keyboard.press('F4')
  await page.keyboard.press('ArrowDown')
  await expect(price).toBeFocused()
})

test('the digits of a form take to each place', async ({ page, request }) => {
  await deleteEverything(request)
  await page.goto('/#/inventory/product')
  const field = (name: string) => page.getByRole('textbox', { name, exact: true })
  await expect(field('Código de barras')).toBeFocused()

  // While writing they need Ctrl, since alone they are part of the text.
  await page.keyboard.press('Control+Numpad7')
  await expect(field('Nombre')).toBeFocused()
  await page.keyboard.type('2')
  await expect(field('Nombre')).toHaveValue('2')
  await page.keyboard.press('Control+Numpad5')
  await expect(field('Costo de compra')).toBeFocused()
  await page.keyboard.press('Control+Digit6')
  await expect(page.getByRole('combobox')).toBeFocused()
  await page.keyboard.press('Control+Numpad3')
  await expect(field('Costo de compra')).toHaveAccessibleDescription('Falta completarlo')

  await page.getByRole('button', { name: 'Elegir foto' }).focus()
  await page.keyboard.press('Numpad8')
  await expect(field('Código de barras')).toBeFocused()
  const chooser = page.waitForEvent('filechooser')
  await page.keyboard.press('Control+Numpad4')
  await chooser
})

test('a variable is written without the mouse', async ({ page }) => {
  await page.goto('/#/variables')
  await page.keyboard.press('NumpadAdd')
  await expect(page.getByRole('textbox', { name: 'Nombre' })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('combobox')).toBeFocused()
  await page.keyboard.press('Control+Numpad2')
  await expect(page.getByRole('checkbox')).toBeChecked()
  await page.keyboard.press('Control+Numpad8')
  await expect(page.getByRole('textbox', { name: 'Nombre' })).toBeFocused()
})
