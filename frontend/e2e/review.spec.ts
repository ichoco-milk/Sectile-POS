import { expect, type Page } from '@playwright/test'
import { createProduct, createVariable, sellProduct } from './backend'
import { pressSlowly } from './keys'
import { linkPCs, networkOf, test, waitUntilShared, type PC } from './pcs'

const LAPICERA = '7891360612551'

const question = (page: Page) => page.getByRole('heading', { level: 2 })
const row = (page: Page, name: string) => page.getByRole('radiogroup', { name })
const option = (page: Page, name: string) => page.getByRole('radio', { name, exact: true })
const productsOf = async (pc: PC) => (await (await pc.request.get('/api/products')).json()).products
const variablesOf = async (pc: PC) => (await (await pc.request.get('/api/variables')).json()).variables

/** Links the PCs, whose names are Caja 1 and Caja 2. */
async function linkWithNames(first: PC, second: PC) {
  await linkPCs(first, second)
  for (const { id, isThis } of (await networkOf(first)).devices) {
    await first.request.put(`/api/network/devices/${id}`, { data: { name: isThis ? 'Caja 1' : 'Caja 2' } })
  }
  await waitUntilShared(first, second)
}

/** Makes each PC do something while the other one is off. */
async function doApart(first: PC, second: PC, inFirst: () => Promise<unknown>, inSecond: () => Promise<unknown>) {
  await second.turnOff()
  await inFirst()
  await first.turnOff()
  await second.turnOn()
  await inSecond()
  await first.turnOn()
  await waitUntilShared(first, second)
}

/** Changes a product as its form does. */
async function change(pc: PC, id: string, changes: object) {
  const { revision } = await (await pc.request.get(`/api/products/${id}`)).json()
  await pc.request.put(`/api/products/${id}`, { data: { revision, ...changes } })
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('makes one of a product that two PCs added, with the keyboard', async ({ page, first, second }) => {
  await linkWithNames(first, second)
  await doApart(
    first,
    second,
    () => createProduct(first.request, 'Lapicera', { barcode: LAPICERA, quantity: 10, costCents: 50_000, formula: '40%' }),
    () => createProduct(second.request, 'Lapicera azul', { barcode: LAPICERA, quantity: 8, formula: '900' }),
  )
  await page.goto('/')
  await expect(page.getByText('Hay 1 cosa para revisar')).toBeVisible()
  await page.getByRole('link', { name: 'Revisar' }).click()

  await expect(question(page)).toHaveText('¿Es el mismo producto?')
  await expect(page.getByText(`Dos PCs cargaron el código ${LAPICERA}`)).toBeVisible()
  // The last one is what stays, unless the user says another thing.
  await expect(row(page, 'Nombre').getByRole('radio', { checked: true })).toHaveAccessibleName('Lapicera azul')
  await expect(row(page, 'Precio').getByRole('radio')).toHaveCount(2)
  await expect(row(page, 'Código de barras')).toBeHidden()

  // Nobody else knows whether they are the same units.
  await page.keyboard.press('Enter')
  await expect(row(page, 'Cantidad')).toHaveAccessibleDescription('Falta elegir cuántas hay')
  await expect(option(page, '10')).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(option(page, '8')).toBeChecked()
  await page.keyboard.press('ArrowRight')
  await expect(option(page, 'Sumar las dos: 18')).toBeChecked()

  // All of the first PC, and then the name of the other one.
  await pressSlowly(page, '1')
  await expect(option(page, '10')).toBeChecked()
  await expect(row(page, 'Precio').getByRole('radio', { checked: true })).toHaveAccessibleName(/\$ 700.*Costo \$ 500, 40%/)
  await option(page, 'Sumar las dos: 18').click()
  // Up and down go to another row, and left and right choose in it.
  for (const focused of ['10', /\$ 700/, 'Lapicera']) {
    await page.keyboard.press('ArrowUp')
    await expect(page.locator(':focus')).toHaveAccessibleName(focused)
  }
  await page.keyboard.press('ArrowRight')
  await expect(option(page, 'Lapicera azul')).toBeChecked()
  await page.keyboard.press('Enter')
  await expect(page.getByText('No hay nada para revisar.')).toBeVisible()

  const joined = [{ name: 'Lapicera azul', barcode: LAPICERA, quantity: 18, priceCents: 70_000 }]
  expect(await productsOf(first)).toMatchObject(joined)
  await waitUntilShared(first, second)
  expect(await productsOf(second)).toMatchObject(joined)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
  await expect(page.getByText('para revisar')).toBeHidden()
})

test('chooses between what two PCs said, leaves it for later, and writes something else', async ({ page, first, second }) => {
  const goma = await createProduct(first.request, 'Goma', { quantity: 5 })
  const regla = await createProduct(first.request, 'Regla')
  await linkWithNames(first, second)
  await doApart(
    first,
    second,
    async () => {
      await change(first, goma, { name: 'Goma blanca', quantity: { kind: 'count', amount: 0 } })
      await first.request.delete(`/api/products/${regla}`)
    },
    async () => {
      await change(second, goma, { name: 'Goma negra', quantity: { kind: 'count', amount: 6 } })
      await change(second, regla, { price: { costCents: null, formula: '700' } })
    },
  )
  await page.goto('/#/review')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Para revisar: 1 de 2')
  await expect(question(page)).toHaveText('Goma negra')
  // It starts with who said something the last.
  await expect(page.getByRole('main')).toContainText(/Caja 2, recién.*Caja 1, recién/)
  await page.keyboard.press('PageDown')
  await expect(question(page)).toHaveText('Regla')
  await expect(page.getByText('Se eliminó en una PC mientras se cambiaba en otra.')).toBeVisible()
  await expect(option(page, 'Dejar')).toBeChecked()
  await pressSlowly(page, '2')
  await expect(option(page, 'Eliminar')).toBeChecked()
  await expect(page.getByRole('button', { name: 'Guardar y editar' })).toBeHidden()
  await page.keyboard.press('Enter')

  await expect(question(page)).toHaveText('Goma negra')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Para revisar: 1 de 1')
  expect(await productsOf(first)).toMatchObject([{ name: 'Goma negra', quantity: 6 }])
  await option(page, '0').click()
  await page.getByRole('button', { name: 'Guardar y editar' }).click()
  const name = page.getByRole('textbox', { name: 'Nombre' })
  await expect(name).toHaveValue('Goma negra')
  await name.fill('Goma de borrar')
  await page.keyboard.press('Enter')
  await expect(page.getByText('No hay nada para revisar.')).toBeVisible()
  expect(await productsOf(first)).toMatchObject([{ name: 'Goma de borrar', quantity: 0 }])
})

test('says that two products or two variables are not the same one', async ({ page, first, second }) => {
  await linkWithNames(first, second)
  await doApart(
    first,
    second,
    async () => {
      await createVariable(first.request, 'LIBRERIA', '30%')
      await createProduct(first.request, 'Cuaderno', { costCents: 100_000, formula: 'LIBRERIA' })
    },
    async () => {
      await createVariable(second.request, 'LIBRERIA', '50%')
      await createProduct(second.request, 'Cuaderno', { costCents: 100_000, formula: 'LIBRERIA' })
    },
  )
  await page.goto('/#/review')
  // The variables come first.
  await expect(question(page)).toHaveText('¿Es la misma variable?')
  await expect(page.getByText('Cambia el precio de 2 productos.')).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(row(page, 'Valor')).toHaveAccessibleDescription('Falta elegir cuánto vale')
  await pressSlowly(page, '3')
  await expect(question(page)).toHaveText('¿Es el mismo producto?')
  expect((await variablesOf(first)).map(({ name, formula }: { name: string; formula: string }) => `${name}=${formula}`).sort()).toEqual([
    'IVA=21%',
    expect.stringMatching(/^LIBRERIA=/),
    expect.stringMatching(/^LIBRERIA_2=/),
  ])
  await pressSlowly(page, '3')
  await expect(page.getByText('No hay nada para revisar.')).toBeVisible()
  expect(await productsOf(first)).toHaveLength(2)
})

test('goes on if another PC decides first', async ({ page, secondPage, first, second }) => {
  const ids = [await createProduct(first.request, 'Goma'), await createProduct(first.request, 'Regla')]
  await linkWithNames(first, second)
  const changeBoth = async (pc: PC, text: string) => {
    for (const id of ids) await change(pc, id, { name: `${id === ids[0] ? 'Goma' : 'Regla'} ${text}` })
  }
  await doApart(
    first,
    second,
    () => changeBoth(first, 'uno'),
    () => changeBoth(second, 'dos'),
  )
  await page.goto('/#/review')
  await secondPage.goto('/#/review')
  await expect(question(page)).toHaveText('Goma dos')
  await expect(question(secondPage)).toHaveText('Goma dos')
  await option(secondPage, 'Goma uno').click()
  await secondPage.keyboard.press('Enter')
  await expect(question(page)).toHaveText('Regla dos')
  await expect(page.getByText('El anterior ya se resolvió en otra PC.')).toBeVisible()
  expect((await productsOf(first)).map(({ name }: { name: string }) => name).sort()).toEqual(['Goma uno', 'Regla dos'])

  // What the user already chose stays while the other PC does something else.
  await option(page, 'Regla uno').click()
  await createProduct(second.request, 'Cuaderno')
  await waitUntilShared(first, second)
  await page.waitForTimeout(2500)
  await expect(option(page, 'Regla uno')).toBeChecked()
  await page.keyboard.press('Enter')
  await expect(secondPage.getByText('No hay nada para revisar.')).toBeVisible()
  await expect(secondPage.getByText('El anterior ya se resolvió en otra PC.')).toBeVisible()
})

test('separates two products that were joined by mistake, with the keyboard', async ({ page, secondPage, first, second }) => {
  await linkWithNames(first, second)
  await doApart(
    first,
    second,
    () => createProduct(first.request, 'Lapicera azul', { barcode: LAPICERA, quantity: 10, formula: '700' }),
    () => createProduct(second.request, 'Lapicera negra', { barcode: LAPICERA, quantity: 8, formula: '900' }),
  )
  await page.goto('/#/review')
  await option(page, 'Sumar las dos: 18').click()
  await page.getByRole('button', { name: 'Guardar y editar' }).click()

  // It asks before losing what the user wrote.
  const separate = page.getByRole('button', { name: 'Separar en dos' })
  await page.getByRole('textbox', { name: 'Nombre' }).fill('Lapicera')
  await separate.click()
  await expect(page.getByRole('dialog', { name: '¿Salir sin guardar?' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Entre los dos: 18 unidades.')).toBeVisible()
  await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Lapicera negra', 'Lapicera azul'])

  // It is sold until the user confirms.
  await waitUntilShared(first, second)
  const [joined] = await productsOf(second)
  await sellProduct(second.request, joined.id, 2)
  await waitUntilShared(first, second)
  const [kept, separated] = await page.getByLabel('Cantidad').all()
  await expect(kept).toBeFocused()
  await page.keyboard.type('5+3')
  await page.keyboard.press('Enter')
  await expect(separated).toBeFocused()
  await expect(separated).toHaveAccessibleDescription('Falta completarla')
  await page.keyboard.type('9')
  await page.keyboard.press('Enter')

  await expect(page).toHaveURL(/inventory\?/)
  await waitUntilShared(first, second)
  await secondPage.goto('/#/inventory')
  for (const screen of [page, secondPage]) {
    await expect(screen.getByRole('link', { name: /Lapicera/ })).toHaveText([/Lapicera azul.*\$ 700.*x9/s, /Lapicera negra.*\$ 900.*x6/s])
  }
  await expect(page.getByRole('link', { name: /Lapicera azul/ })).toHaveAttribute('aria-current', 'true')
  // Nobody is asked whether they are the same one again, and there is nothing else to separate.
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Inventario' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Revisar' })).toBeHidden()
  await page.goto(`/#/inventory/separate?product=${joined.id}`)
  await expect(page.getByRole('status')).toHaveText('Este producto ya se separó.')
})
