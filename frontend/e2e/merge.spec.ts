import { expect, type Page } from '@playwright/test'
import { createProduct, createVariable } from './backend'
import { pressSlowly } from './keys'
import { networkOf, test, waitUntilShared, type PC } from './pcs'

const LAPICERA = '7891360612551'

const main = (page: Page) => page.getByRole('main')
const notice = (page: Page) => page.getByRole('alert').filter({ hasText: 'quiere unirse con esta PC' })
const nameInWindows = async (pc: PC) => (await networkOf(pc)).devices[0].info.name

/** Each product, with its units and its price. */
async function inventoryOf(pc: PC): Promise<string[]> {
  const { products } = await (await pc.request.get('/api/products')).json()
  return products
    .map(({ name, quantity, priceCents }: { name: string; quantity: number; priceCents: number }) => `${name} x${quantity} ${priceCents}`)
    .sort()
}

/** Writes in the second PC the code of the first one. */
async function askToLink(page: Page, secondPage: Page) {
  await page.goto('/')
  await secondPage.goto('/#/devices')
  await secondPage.getByRole('button', { name: 'Escanear' }).click()
  await secondPage.getByRole('button', { name: 'Unir' }).click()
  const code = await notice(page).locator('output').innerText()
  await secondPage.getByRole('textbox', { name: 'Código' }).fill(code.replace(/\s/g, ''))
  await secondPage.keyboard.press('Enter')
}

test.beforeEach(({ secondPage }) => {
  secondPage.on('pageerror', (error) => {
    throw error
  })
})

test('shows how two PCs with data would be together before linking them, with the keyboard', async ({ page, secondPage, first, second }) => {
  await createVariable(first.request, 'LIBRERIA', '30%')
  await createVariable(second.request, 'LIBRERIA', '50%')
  await createProduct(first.request, 'Goma', { quantity: 3, costCents: 10_000, formula: 'LIBRERIA' })
  await createProduct(second.request, 'GOMA', { quantity: 4, costCents: 10_000, formula: 'LIBRERIA' })
  await createProduct(first.request, 'Lapicera', { barcode: LAPICERA, quantity: 10, formula: '500' })
  await createProduct(second.request, 'Lapicera azul', { barcode: LAPICERA, quantity: 8, formula: '500' })
  await createProduct(first.request, 'Regla')
  await createProduct(second.request, 'Cuaderno', { quantity: 2 })
  const name = await nameInWindows(first)

  // The smallest window, where not everything fits.
  await secondPage.setViewportSize({ width: 640, height: 480 })
  await askToLink(page, secondPage)
  await expect(notice(page)).toContainText(`Las dos tienen datos. Seguí en ${await nameInWindows(second)}`)
  await expect(notice(page).locator('output')).toBeHidden()
  await expect(secondPage.getByRole('heading', { level: 1 })).toHaveText(`Unir con ${name}`)
  await expect(main(secondPage)).toContainText('Antes de los productos hay 1 variable para resolver')
  await expect(secondPage.getByRole('heading', { level: 2 })).toHaveText('¿Es la misma variable?')
  // Both PCs may have the same name.
  await expect(main(secondPage)).toContainText(/Esta PC, recién/)
  const values = secondPage.getByRole('radiogroup', { name: 'Valor' })
  await secondPage.getByRole('radio', { name: '30%' }).click()
  await expect(values.getByRole('radio', { checked: true })).toHaveAccessibleName(/30%/)
  await secondPage.keyboard.press('Enter')

  await expect(secondPage.getByRole('listitem')).toHaveText([
    '1 producto es igual en las dos',
    '1 producto está en las dos, con algo distinto',
    `1 producto está solo en ${name}`,
    '1 producto está solo en esta PC',
  ])
  // Nothing changed yet in any of the two.
  expect(await inventoryOf(second)).toEqual(['Cuaderno x2 100000', 'GOMA x4 15000', 'Lapicera azul x8 50000'])
  await expect(secondPage.getByRole('radio', { name: 'Revisarlos uno por uno' })).toBeFocused()
  await pressSlowly(secondPage, 'Enter')
  const units = secondPage.getByRole('radiogroup', { name: '¿Cuántas unidades hay de los que están en las dos?' })
  await expect(units).toHaveAccessibleDescription('Falta elegir cuántas unidades hay')
  await expect(units.getByRole('radio').first()).toBeFocused()
  // It moves to where that is, and the title bar stays.
  await expect(units.getByRole('radio').first()).toBeInViewport({ ratio: 1 })
  await expect(secondPage.getByRole('banner')).toBeInViewport({ ratio: 1 })
  await pressSlowly(secondPage, 'Space')
  await expect(secondPage.getByRole('radio', { name: 'Sumar las de las dos' })).toBeChecked()
  await pressSlowly(secondPage, 'Enter')

  await expect(main(secondPage)).toContainText(`Listo. Esta PC y ${name} ya comparten sus datos.`)
  await expect(main(secondPage)).toContainText('Queda 1 cosa para revisar')
  await expect(notice(page)).toBeHidden()
  await waitUntilShared(first, second)
  for (const pc of [first, second]) {
    expect(await inventoryOf(pc)).toEqual(['Cuaderno x2 100000', 'GOMA x7 13000', 'Lapicera azul x8 50000', 'Lapicera x10 50000', 'Regla x0 100000'])
  }
  await expect(secondPage.getByRole('link', { name: 'Revisar ahora' })).toBeFocused()
  await pressSlowly(secondPage, 'Enter')
  await expect(secondPage.getByRole('heading', { level: 2 })).toHaveText('¿Es el mismo producto?')
})

test('leaving in any of the two PCs changes nothing', async ({ page, secondPage, first, second }) => {
  await createProduct(first.request, 'Goma')
  await createProduct(second.request, 'Regla')
  const name = await nameInWindows(first)
  await askToLink(page, secondPage)
  await expect(secondPage.getByRole('listitem')).toHaveText([`1 producto está solo en ${name}`, '1 producto está solo en esta PC'])
  await secondPage.keyboard.press('Escape')
  await expect(secondPage.getByRole('button', { name: 'Escanear' })).toBeVisible()
  await expect(notice(page)).toBeHidden()

  await askToLink(page, secondPage)
  await expect(secondPage.getByRole('listitem')).toHaveCount(2)
  await notice(page).getByRole('button', { name: 'Cancelar' }).click()
  await expect(notice(page)).toBeHidden()
  await secondPage.getByRole('button', { name: 'Unir' }).click()
  await expect(secondPage.getByRole('alert')).toHaveText('Ese código ya no sirve. Pedí otro')
  await expect(secondPage.getByRole('link', { name: 'Ir a Equipos' })).toBeFocused()
  await pressSlowly(secondPage, 'Enter')
  await expect(main(secondPage)).toContainText('Esta PC trabaja sola')
  expect(await inventoryOf(first)).toEqual(['Goma x0 100000'])
  expect(await inventoryOf(second)).toEqual(['Regla x0 100000'])

  // And it can still be done, without anything to answer.
  await askToLink(page, secondPage)
  await expect(main(secondPage)).toContainText('Al unirlas, las dos van a tener todo')
  await pressSlowly(secondPage, 'Enter')
  await expect(main(secondPage)).toContainText('ya comparten sus datos')
  await waitUntilShared(first, second)
  expect(await inventoryOf(first)).toEqual(['Goma x0 100000', 'Regla x0 100000'])
})
