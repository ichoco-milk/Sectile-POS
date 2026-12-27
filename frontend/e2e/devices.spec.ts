import { expect, type Page } from '@playwright/test'
import { createProduct, createVariable, sellProduct } from './backend'
import { pressSlowly, scan } from './keys'
import { linkPCs, networkOf, test, waitUntilShared, type PC } from './pcs'

const LAPICERA = '7891360612551'

/** Those of the network, which are above those that were found. */
const devices = (page: Page) => page.getByRole('main').getByRole('list').first().getByRole('listitem')
const notice = (page: Page) => page.getByRole('alert').filter({ hasText: 'quiere unirse con esta PC' })
const codeField = (page: Page) => page.getByRole('textbox', { name: 'Código' })
const card = (page: Page, name: string) => page.getByRole('listitem').filter({ hasText: name })
const dialog = (page: Page) => page.getByRole('dialog')

/** Presses Enter after a scan. Sooner, it would be the second one of a scanner that writes two. */
async function accept(page: Page) {
  await page.waitForTimeout(60)
  await page.keyboard.press('Enter')
}

async function codeOf(page: Page): Promise<string> {
  return (await notice(page).locator('output').innerText()).replace(/\s/g, '')
}

async function changePrice(pc: PC, id: string, formula: string) {
  await pc.request.put(`/api/products/${id}`, { data: { price: { costCents: null, formula } } })
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('links two PCs with a code, and then they share everything', async ({ page, secondPage, first, second }) => {
  const id = await createProduct(first.request, 'Lapicera', { barcode: LAPICERA, quantity: 5 })
  await page.goto('/#/sell')

  await secondPage.goto('/')
  await secondPage.getByRole('link', { name: 'Equipos' }).click()
  await expect(secondPage.getByText('Esta PC trabaja sola')).toBeVisible()
  await expect(devices(secondPage)).toHaveText([/Esta PC/])
  await secondPage.getByRole('button', { name: 'Escanear' }).click()
  await secondPage.getByRole('button', { name: 'Unir' }).click()
  // It appears wherever the user is, without getting in the way of the scanner.
  const code = await codeOf(page)
  await scan(page, LAPICERA)
  await expect(card(page, 'Lapicera')).toBeVisible()
  await expect(notice(page)).toBeVisible()

  await expect(codeField(secondPage)).toBeFocused()
  await secondPage.keyboard.type('123')
  await secondPage.keyboard.press('Enter')
  await expect(codeField(secondPage)).toHaveAccessibleDescription('Son 6 números')
  await codeField(secondPage).fill(code === '000000' ? '000001' : '000000')
  await secondPage.keyboard.press('Enter')
  await expect(codeField(secondPage)).toHaveAccessibleDescription('No es el código que muestra la otra PC')
  await codeField(secondPage).fill(`${code.slice(0, 3)} ${code.slice(3)}`)
  await secondPage.keyboard.press('Enter')

  await expect(dialog(secondPage)).toBeHidden()
  await expect(devices(secondPage)).toHaveText([/Tickets A-.*Conectada/, /Tickets B-.*Esta PC/])
  await expect(secondPage.getByText('Todo lo de esta PC ya está copiado en otra')).toBeVisible()
  await expect(notice(page)).toBeHidden()
  await devices(secondPage).first().getByRole('button').click()
  await secondPage.getByRole('textbox', { name: 'Nombre' }).fill('Mostrador')
  await secondPage.keyboard.press('Enter')
  await expect(devices(secondPage).first()).toContainText('Mostrador')

  // The screens of each PC change with what the other does, and what is selected stays so.
  await page.goto('/#/inventory')
  await expect(page.getByRole('main').getByRole('link', { name: 'Lapicera' })).toBeFocused()
  await sellProduct(second.request, id, 2)
  await expect(card(page, 'Lapicera')).toContainText('3 unidades')
  await createProduct(second.request, 'Goma')
  await expect(card(page, 'Goma')).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: 'Lapicera' })).toBeFocused()
  await expect(page.locator('[aria-current=true]')).toContainText('Lapicera')
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Equipos' })).toContainText('2 de 2 conectadas')
  await page.getByRole('link', { name: 'Equipos' }).click()
  await expect(devices(page)).toHaveText([/Mostrador.*Esta PC/, /Conectada/])
})

test('a code can be canceled in any of the two PCs, and the PC found by its IP', async ({ page, secondPage }) => {
  await page.goto('/')
  await secondPage.goto('/#/devices')
  await secondPage.keyboard.press('NumpadAdd')
  const address = secondPage.getByRole('textbox', { name: 'Buscarla por su IP' })
  await address.fill('Caja 1')
  await address.press('Enter')
  await expect(address).toHaveAccessibleDescription('Escribí una IP, como 192.168.1.20')
  await address.fill('127.0.0.1')
  await address.press('Enter')
  await secondPage.getByRole('button', { name: 'Unir' }).click()
  await notice(page).getByRole('button', { name: 'Cancelar' }).click()
  await expect(notice(page)).toBeHidden()
  await codeField(secondPage).fill('123456')
  await secondPage.keyboard.press('Enter')
  await expect(dialog(secondPage).getByRole('alert')).toContainText('Ese código ya no sirve')

  await secondPage.getByRole('button', { name: 'Pedir otro código' }).click()
  await expect(notice(page)).toBeVisible()
  await expect(codeField(secondPage)).toBeFocused()
  await secondPage.keyboard.press('Escape')
  await expect(notice(page)).toBeHidden()
  await expect(secondPage.getByText('Esta PC trabaja sola')).toBeVisible()
})

test('a PC sees the one that is looking for it without scanning, and shows its code above a dialog', async ({ page, secondPage, second }) => {
  await page.goto('/#/devices')
  await expect(page.getByText('Esta PC trabaja sola')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Unir' })).toBeHidden()
  await secondPage.goto('/#/devices')
  await expect(page.getByRole('button', { name: 'Unir' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Escanear' })).toBeVisible()

  await page.goto('/#/variables')
  await secondPage.getByRole('button', { name: 'Unir' }).click()
  const code = notice(page).locator('output')
  await expect(code).toBeVisible()
  // It has to look the same, not under the dialog nor darkened by what is behind it.
  const clip = (await code.boundingBox())!
  const alone = await page.screenshot({ clip })
  await page.keyboard.press('F1')
  await expect(dialog(page)).toBeVisible()
  expect((await page.screenshot({ clip })).equals(alone)).toBe(true)
  await codeField(secondPage).fill(await codeOf(page))
  await secondPage.keyboard.press('Enter')
  await expect(notice(page)).toBeHidden()
  await expect(dialog(page)).toBeVisible()
  await expect(async () => expect((await networkOf(second)).isJoined).toBe(true)).toPass()
})

test('if both PCs ask, only one shows a code and the other one waits for it', async ({ page, secondPage }) => {
  await page.goto('/#/devices')
  await secondPage.goto('/#/devices')
  await page.getByRole('button', { name: 'Unir' }).click()
  await expect(codeField(page)).toBeVisible()
  await expect(notice(secondPage)).toBeVisible()
  const code = await codeOf(secondPage)

  await secondPage.getByRole('button', { name: 'Unir' }).click()
  await expect(dialog(secondPage)).toBeHidden()
  await expect(notice(secondPage)).toBeVisible()
  expect(await codeOf(secondPage)).toBe(code)
  await codeField(page).fill(code)
  await page.keyboard.press('Enter')
  await expect(devices(page)).toHaveCount(2)
  await expect(devices(secondPage)).toHaveCount(2)
})

test('counts what no other PC has, and warns about those that are off', async ({ page, first, second }) => {
  const id = await createProduct(first.request, 'Lapicera')
  await createVariable(first.request, 'GANANCIA', '40%')
  await linkPCs(first, second)
  const { devices: linked } = await networkOf(first)
  const other = linked.find(({ isThis }) => !isThis)!
  await first.request.put(`/api/network/devices/${other.id}`, { data: { name: 'Caja 2' } })
  await waitUntilShared(first, second)
  await second.turnOff()

  await page.goto('/')
  const link = page.getByRole('link', { name: 'Equipos' })
  await expect(link).toContainText('1 de 2 conectadas')
  await changePrice(first, id, '1200')
  await expect(link).toContainText('1 cambio sin copiar en otra PC')

  await page.goto('/#/inventory')
  await page.getByRole('button', { name: 'Eliminar Lapicera' }).click()
  await expect(dialog(page)).toContainText('Caja 2 no está conectada, y lo va a seguir viendo hasta que se conecte.')
  await page.keyboard.press('Escape')
  await page.goto(`/#/inventory/product?product=${id}`)
  await expect(page.getByText('Caja 2 no está conectada')).toBeHidden()
  await page.getByRole('textbox', { name: 'Cantidad' }).fill('8')
  await expect(page.getByText('Caja 2 no está conectada')).toBeVisible()

  await page.goto('/#/devices')
  await expect(page.getByText('Hay 1 cambio que todavía no está en otra PC.')).toBeVisible()
  await expect(card(page, 'Caja 2')).toContainText('ista recién')
  await second.turnOn()
  await expect(card(page, 'Caja 2')).toContainText('Conectada')
  await expect(page.getByText('Todo lo de esta PC ya está copiado en otra')).toBeVisible()
})

test('asks which product it is if two PCs gave them the same barcode', async ({ page, first, second }) => {
  await linkPCs(first, second)
  await second.turnOff()
  await createProduct(first.request, 'Lapicera azul', { barcode: LAPICERA })
  await first.turnOff()
  await second.turnOn()
  await createProduct(second.request, 'Lapicera negra', { barcode: LAPICERA, formula: '1500' })
  await first.turnOn()
  await waitUntilShared(first, second)

  await page.goto('/#/sell')
  await scan(page, LAPICERA)
  await expect(dialog(page)).toContainText('¿Cuál es?')
  const options = dialog(page).getByRole('listitem')
  await expect(options).toHaveCount(2)
  await expect(options.first().getByRole('button')).toBeFocused()
  await pressSlowly(page, 'ArrowDown')
  await expect(options.nth(1).getByRole('button')).toBeFocused()
  const chosen = await options.nth(1).innerText()
  await accept(page)
  await expect(dialog(page)).toBeHidden()
  const [name, price] = chosen.split(/\s*\n\s*/)
  await expect(page.getByRole('main').getByRole('listitem')).toContainText(name)
  await expect(page.getByRole('main').locator('output')).toHaveText(price)
})

test('a product that another PC changes stays up to date, without losing what the user wrote', async ({ page, first, second }) => {
  const id = await createProduct(first.request, 'Lapicera', { quantity: 5 })
  await linkPCs(first, second)
  await page.goto(`/#/inventory/product?product=${id}`)
  const price = page.getByRole('combobox', { name: 'Precio de venta' })
  const name = page.getByRole('textbox', { name: 'Nombre' })
  await expect(price).toHaveValue('1000')
  await changePrice(second, id, '1200')
  await expect(price).toHaveValue('1200')

  await name.fill('Lapicera azul')
  // What was sold does not matter to whoever is writing.
  await sellProduct(second.request, id, 1)
  await waitUntilShared(first, second)
  await changePrice(second, id, '1300')
  await expect(page.getByText('Otra PC acaba de cambiar este producto')).toBeVisible()
  await expect(name).toHaveValue('Lapicera azul')
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(card(page, 'Lapicera azul')).toContainText('$ 1.300')
  await expect(card(page, 'Lapicera azul')).toContainText('4 unidades')

  await page.goto(`/#/inventory/product?product=${id}`)
  await name.fill('Lapicera negra')
  // If the other PC did not know the new name, the product would stay.
  await waitUntilShared(first, second)
  await second.request.delete(`/api/products/${id}`)
  await expect(page.getByText('Otra PC acaba de eliminar este producto')).toBeVisible()
})

test('takes a PC out of the network, and links it again', async ({ page, secondPage, first, second }) => {
  const id = await createProduct(first.request, 'Lapicera', { quantity: 5 })
  await linkPCs(first, second)
  for (const { id, isThis } of (await networkOf(first)).devices) {
    await first.request.put(`/api/network/devices/${id}`, { data: { name: isThis ? 'Mostrador' : 'Caja 2' } })
  }
  await waitUntilShared(first, second)
  await secondPage.goto('/#/devices')
  await expect(secondPage.getByText('Todo lo de esta PC ya está copiado en otra')).toBeVisible()

  await page.goto('/#/devices')
  await card(page, 'Caja 2').getByRole('button').click()
  await expect(dialog(page)).toHaveAccessibleName('Caja 2')
  await page.keyboard.press('Control+2')
  await expect(dialog(page)).toHaveAccessibleName('¿Quitar Caja 2 de la red?')
  await expect(dialog(page)).not.toContainText('Ahora no está conectada')
  await page.keyboard.press('Escape')
  await expect(devices(page)).toHaveCount(2)
  await card(page, 'Caja 2').getByRole('button').click()
  await dialog(page).getByRole('button', { name: 'Quitar de la red' }).click()
  await page.keyboard.press('Enter')
  await expect(devices(page)).toHaveCount(1)
  await expect(page.getByText('Esta PC trabaja sola')).toBeVisible()

  // The other one goes on working, and knows why it is alone.
  await expect(secondPage.getByText('Otra PC quitó a esta de la red')).toBeVisible()
  await expect(devices(secondPage)).toHaveText([/Caja 2.*Tickets B-.*Esta PC/])
  await sellProduct(second.request, id, 2)
  await expect(secondPage.getByText('Hay 1 cambio que las otras no tienen')).toBeVisible()
  await secondPage.goto('/')
  await expect(secondPage.getByRole('link', { name: 'Equipos' })).toContainText('Fuera de la red')

  await secondPage.goto('/#/devices')
  await secondPage.getByRole('button', { name: 'Escanear' }).click()
  await card(secondPage, 'Mostrador').getByRole('button').click()
  await expect(notice(page)).toContainText('Caja 2')
  await codeField(secondPage).fill(await codeOf(page))
  await secondPage.keyboard.press('Enter')
  await expect(devices(page)).toHaveText([/Mostrador.*Esta PC/, /Caja 2.*Conectada/])
  await waitUntilShared(first, second)
  await page.goto('/#/inventory')
  await expect(card(page, 'Lapicera')).toContainText('3 unidades')
})

test('a PC can leave the network, and one that was taken out can go on alone', async ({ page, secondPage, first, second }) => {
  await createProduct(first.request, 'Lapicera')
  await linkPCs(first, second)
  await first.turnOff()
  await createProduct(second.request, 'Goma')
  await secondPage.goto('/#/devices')
  await secondPage.getByRole('button', { name: 'Cambiar nombre o salir de la red' }).click()
  await dialog(secondPage).getByRole('button', { name: 'Salir de la red' }).click()
  await expect(dialog(secondPage)).toContainText('Hay 1 cambio que todavía no está en otra PC')
  await secondPage.keyboard.press('Enter')
  await expect(secondPage.getByText('Esta PC trabaja sola')).toBeVisible()
  await expect(devices(secondPage)).toHaveCount(1)
  // The other one learns it when it comes back.
  await first.turnOn()
  await page.goto('/#/devices')
  await expect(page.getByText('Esta PC trabaja sola')).toBeVisible()

  await linkPCs(first, second)
  const { devices: linked } = await networkOf(second)
  await second.request.delete(`/api/network/devices/${linked.find(({ isThis }) => !isThis)!.id}`)
  await page.getByRole('button', { name: 'Seguir sola' }).click()
  await expect(page.getByText('Esta PC trabaja sola')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Seguir sola' })).toBeHidden()
})
