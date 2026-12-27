import { expect, test, type Page } from '@playwright/test'
import { createProduct, createVariable, deleteEverything } from './backend'
import { pressSlowly } from './keys'

const formula = (page: Page, name = 'Precio de venta') => page.getByRole('combobox', { name })
const option = (page: Page) => page.getByRole('option')
/** The pieces of the formula that are painted as a kind of token. */
const painted = (page: Page, kind: string) => page.locator(`[data-kind=${kind}]`)

test.beforeEach(({ request }) => deleteEverything(request))

test('manages the variables without the mouse', async ({ page }) => {
  await page.goto('/')
  await page.keyboard.press('Numpad2')
  await expect(page.getByRole('listitem')).toHaveCount(1)

  for (const [name, value] of [['lapices', '30%'], ['De Lista', 'Lapices + iVa']]) {
    await page.keyboard.press('NumpadAdd')
    await expect(page.getByRole('textbox', { name: 'Nombre' })).toBeFocused()
    await page.keyboard.type(name)
    await page.keyboard.press('Tab')
    await page.keyboard.type(value)
    await page.keyboard.press('Enter')
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(page.locator('[aria-current=true]')).toContainText(value.toUpperCase())
  }
  await expect(page.getByRole('listitem')).toHaveText([
    /DE_LISTA = LAPICES \+ IVA/,
    /IVA = 21%/,
    /LAPICES = 30%/,
  ])

  await pressSlowly(page, 'Numpad2', 'Numpad2', 'NumpadSubtract', 'Enter')
  await expect(page.getByRole('listitem')).toHaveText([/DE_LISTA = 30% \+ IVA/, /IVA/])
})

test('changes the prices of its products, which outlive it', async ({ page, request }) => {
  await createVariable(request, 'LAPICES', '30%')
  await createProduct(request, 'Lápiz', { costCents: 100_000, formula: 'LAPICES + IVA' })
  await page.goto('/#/variables')

  await page.getByRole('button', { name: /^LAPICES/ }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Cambia el precio de 1 producto.')
  await formula(page, 'Valor').fill('35%')
  await dialog.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByRole('listitem').last()).toContainText('35%')

  await page.getByRole('button', { name: 'Eliminar' }).click()
  await expect(dialog).toContainText('La usa 1 producto, que conserva su precio.')
  await dialog.getByRole('button', { name: 'Eliminar' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(1)
  await page.goto('/#/inventory')
  await expect(page.getByRole('listitem')).toContainText('$ 1.633,50')
})

test('marks a variable as a tax', async ({ page }) => {
  await page.goto('/#/variables')
  const tax = page.getByRole('checkbox', { name: /^Es un impuesto/ })
  await page.getByRole('button', { name: /^IVA/ }).click()
  await expect(tax).toBeChecked()
  await tax.uncheck()
  await page.getByRole('button', { name: 'Guardar' }).click()
  await expect(page.getByRole('dialog')).toBeHidden()
  await page.getByRole('button', { name: /^IVA/ }).click()
  await expect(tax).not.toBeChecked()
})

test('warns that deleting a tax turns it into profit', async ({ page, request }) => {
  await createProduct(request, 'Goma', { costCents: 100_000, formula: 'IVA' })
  const product = async () => (await (await request.get('/api/products')).json()).products[0]
  expect(await product()).toMatchObject({ priceCents: 121_000, profitCents: 0 })
  await page.goto('/#/variables')
  await page.getByRole('button', { name: 'Eliminar' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('conserva su precio. Pero deja de contar como impuesto')
  await dialog.getByRole('button', { name: 'Eliminar' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(0)
  expect(await product()).toMatchObject({ priceCents: 121_000, profitCents: 21_000 })
})

test('explains what is wrong with a variable', async ({ page, request }) => {
  await createVariable(request, 'A', '1')
  await createVariable(request, 'B', 'A + 1')
  await page.goto('/#/variables')
  await page.getByRole('button', { name: /^A = 1/ }).click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: 'Guardar' })

  await formula(page, 'Valor').fill('B + 1')
  await save.click()
  await expect(formula(page, 'Valor')).toHaveAccessibleDescription('La variable termina usándose a sí misma')
  await formula(page, 'Valor').fill('5 +')
  await expect(formula(page, 'Valor')).toHaveAccessibleDescription('Falta algo después de «+»')
  await formula(page, 'Valor').fill('5')

  const name = dialog.getByRole('textbox', { name: 'Nombre' })
  await name.fill('2X1')
  await expect(name).toHaveAccessibleDescription(/^Solo letras/)
  await name.fill('iva')
  await save.click()
  await expect(dialog.getByRole('alert')).toHaveText('Ese nombre ya está en uso')
  await expect(name).toHaveValue('IVA')
})

test('paints the names that exist, and marks those that do not', async ({ page, request }) => {
  await createVariable(request, 'LAPICES', '30%')
  await page.goto('/#/inventory/product')
  await formula(page).fill('5 + LAPICES + LAPISES * 2')

  await expect(painted(page, 'variable')).toHaveText('LAPICES')
  await expect(painted(page, 'unknown')).toHaveText('LAPISES')
  await expect(painted(page, 'invalid')).toHaveText('*')
  const [known, unknown] = await Promise.all(
    [painted(page, 'variable'), painted(page, 'unknown')].map((token) =>
      token.evaluate((element) => {
        const { color, textDecorationLine, textDecorationStyle } = getComputedStyle(element)
        return { color, underline: `${textDecorationLine} ${textDecorationStyle}` }
      }),
    ),
  )
  expect(known).toEqual({ color: 'rgb(47, 95, 196)', underline: 'none solid' })
  expect(unknown).toEqual({ color: 'rgb(163, 54, 43)', underline: 'underline wavy' })
})

test('shows what a name stands for, under the mouse and under the cursor', async ({ page, request }) => {
  await createVariable(request, 'LAPICES', '30%')
  await createVariable(request, 'LISTA', 'LAPICES + IVA')
  await page.goto('/#/inventory/product')
  await page.getByRole('textbox', { name: 'Costo de compra' }).fill('1000')
  await formula(page).fill('LAPICES + LISTA')
  const value = page.getByRole('tooltip')
  await expect(value).toHaveText('LISTA = 30% + 21%')

  await page.keyboard.press('Home')
  await expect(value).toHaveText('LAPICES = 30%')

  const { x, y, width, height } = (await painted(page, 'variable').last().boundingBox())!
  await page.mouse.move(x + width / 2, y + height / 2)
  await expect(value).toHaveText('LISTA = 30% + 21%')
  const bubble = (await value.boundingBox())!
  expect(bubble.y + bubble.height).toBeLessThanOrEqual(y)
  expect(Math.abs(bubble.x - x)).toBeLessThan(2)
})

test('completes the name under the cursor', async ({ page, request }) => {
  for (const name of ['LAPICES', 'PAPELES', 'LÁMINAS']) await createVariable(request, name, '10%')
  await page.goto('/#/inventory/product')
  await formula(page).fill('')

  // Without accents, and first those that start with what is written.
  await page.keyboard.type('la')
  await expect(option(page)).toHaveText([/^LAPICES/, /^LÁMINAS/])
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Tab')
  await expect(formula(page)).toHaveValue('LÁMINAS')
  await expect(option(page)).toHaveCount(0)

  // However it is written, it becomes capitals, and the cursor stays where it was.
  for (const written of ['iva', 'IvA', 'iVa']) {
    await formula(page).fill('')
    await page.keyboard.type(written.slice(0, 2))
    await expect(option(page)).toHaveText([/^IVA/])
    await page.keyboard.type(written.slice(2))
    await expect(formula(page)).toHaveValue('IVA')
    await expect(painted(page, 'variable')).toHaveText('IVA')
  }
  await page.keyboard.press('Home')
  await page.keyboard.type('pa')
  await expect(formula(page)).toHaveValue('PAIVA')

  // In the middle of the text, it replaces only that name.
  await formula(page).fill('5 + pap + IVA')
  for (let i = 0; i < 6; i++) await page.keyboard.press('ArrowLeft')
  await page.keyboard.type('e')
  await page.keyboard.press('Enter')
  await expect(formula(page)).toHaveValue('5 + PAPELES + IVA')
  await page.keyboard.type('!')
  await expect(formula(page)).toHaveValue('5 + PAPELES! + IVA')

  await formula(page).fill('')
  await page.keyboard.press('F4')
  await expect(option(page)).toHaveText([/^IVA/, /^LAPICES/, /^LÁMINAS/, /^PAPELES/])
  await option(page).filter({ hasText: 'IVA' }).click()
  await expect(formula(page)).toHaveValue('IVA')
  await expect(formula(page)).toBeFocused()
})
