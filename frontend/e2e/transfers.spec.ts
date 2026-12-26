import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import type { Transfer, TransferSearchResponse } from '../src/contract'
import { createProduct, deleteEverything } from './backend'
import { pressSlowly } from './keys'

// Mercado Pago is never asked: the tests answer for it. What the backend does with its answers is in internal/payments.

const ALIAS = 'kiosco.lapiz.mp'
const SINCE = '2026-12-26T21:00:00Z'

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Cobrar' })
const charged = (page: Page) => page.getByRole('status').filter({ hasText: 'cobrada' })

/** An ID that no other sale has, because sales cannot be deleted. */
const transfer = (): Transfer => ({ id: crypto.randomUUID(), amountCents: 435_050, arrivedAt: '2026-12-26T21:20:00Z' })

/** Answers each search with what `answer` returns, or with an error. It returns the addresses of the searches. */
async function fakeSearch(page: Page, answer: () => Partial<TransferSearchResponse> | string) {
  const asked: URL[] = []
  await page.route('**/api/payments/account', (route) => route.fulfill({ json: { isConnected: true, name: 'KIOSCO' } }))
  await page.route('**/api/payments/transfers/search?*', async (route) => {
    asked.push(new URL(route.request().url()))
    const result = answer()
    if (typeof result === 'string') {
      await route.fulfill({ status: 502, json: { error: { code: result, message: '' } } })
    } else {
      await route.fulfill({ json: { since: SINCE, transfers: [], isSure: false, ...result } })
    }
  })
  return asked
}

/** Opens the dialog that charges one product with a transfer. */
async function chargeWithTransfer(page: Page, request: APIRequestContext) {
  await deleteEverything(request)
  await request.put('/api/payments/settings', { data: { cashStepCents: 1000, transferAlias: ALIAS } })
  const id = await createProduct(request, 'Yerba', { formula: '4350,50' })
  await page.goto(`/#/sell?product=${id}`)
  await expect(page.getByRole('main').locator('output')).toHaveText('$ 4.350,50')
  await page.getByRole('button', { name: 'Cobrar' }).click()
  await expect(dialog(page)).toBeVisible()
  await page.keyboard.press('Control+9')
  await expect(dialog(page)).toContainText(ALIAS)
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('charges by itself when the transfer arrives', async ({ page, request }) => {
  await page.clock.install()
  let found: Partial<TransferSearchResponse> = {}
  const asked = await fakeSearch(page, () => found)
  await chargeWithTransfer(page, request)
  await expect(dialog(page)).toContainText('Esperando la transferencia')
  await expect.poll(() => asked.length).toBe(1)
  found = { transfers: [transfer()], isSure: true }
  await page.clock.runFor(3_000)
  await expect(charged(page)).toContainText('$ 4.350,50')
  await expect(charged(page)).toContainText('La transferencia llegó a Mercado Pago')
  await expect(dialog(page)).toBeHidden()
  expect(asked.map(({ searchParams }) => [searchParams.get('amount'), searchParams.get('since')])).toEqual([
    ['435050', null],
    ['435050', SINCE],
  ])

  // Nobody waits any more.
  await page.clock.runFor(30_000)
  expect(asked).toHaveLength(2)
  await page.getByRole('link', { name: 'Ver la venta' }).click()
  await expect(page.getByText('La transferencia llegó a Mercado Pago')).toBeVisible()
})

test('asks whose it is when it is not sure', async ({ page, request }) => {
  const candidates = [transfer(), transfer()]
  await fakeSearch(page, () => ({ transfers: candidates }))
  await chargeWithTransfer(page, request)
  await expect(dialog(page).getByRole('button', { name: 'Es esta' })).toHaveCount(2)
  await expect(charged(page)).toHaveCount(0)
  await dialog(page).getByRole('button', { name: 'Es esta' }).last().click()
  await expect(charged(page)).toBeVisible()
  const { sales } = await (await request.get('/api/sales')).json()
  const sale = await (await request.get(`/api/sales/${sales[0].id}`)).json()
  expect(sale.payments[0].transferId).toBe(candidates[1].id)
})

test('a transfer that another sale used does not charge, and does not try for ever', async ({ page, request }) => {
  await page.clock.install()
  const used = transfer()
  await request.put(`/api/sales/${crypto.randomUUID()}`, {
    data: {
      items: [{ productId: 'x', name: 'Otra', quantity: 1, priceCents: used.amountCents }],
      payments: [{ method: 'transfer', amountCents: used.amountCents, receivedCents: null, transferId: used.id }],
    },
  })
  let saves = 0
  page.on('request', (sent) => (saves += sent.method() === 'PUT' && sent.url().includes('/api/sales/') ? 1 : 0))
  const asked = await fakeSearch(page, () => ({ transfers: [used], isSure: true }))
  await chargeWithTransfer(page, request)
  await expect(dialog(page).getByRole('alert')).toHaveText('Esa transferencia ya pagó otra venta')
  await page.clock.runFor(10_000)
  await expect.poll(() => asked.length).toBeGreaterThan(1)
  expect(saves).toBe(1)
})

test('without internet the cashier charges', async ({ page, request }) => {
  await fakeSearch(page, () => 'mercadopago_offline')
  await chargeWithTransfer(page, request)
  await expect(dialog(page)).toContainText('Mercado Pago no responde. Fijate si hay internet.')
  await expect(dialog(page)).toContainText('fijate vos en tu cuenta')
  await pressSlowly(page, 'Numpad3')
  await expect(charged(page)).toBeVisible()
  await expect(charged(page)).not.toContainText('La transferencia llegó')
})

test('stops looking when it is closed, and after a while', async ({ page, request }) => {
  await page.clock.install()
  const asked = await fakeSearch(page, () => ({}))
  await chargeWithTransfer(page, request)
  await expect.poll(() => asked.length).toBe(1)
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()
  await page.clock.runFor(30_000)
  expect(asked).toHaveLength(1)

  await page.getByRole('button', { name: 'Cobrar' }).click()
  await page.keyboard.press('Control+9')
  await expect.poll(() => asked.length).toBe(2)
  await page.clock.fastForward(11 * 60_000)
  await expect(dialog(page).getByRole('button', { name: 'Seguir esperando' })).toBeVisible()
  await dialog(page).getByRole('button', { name: 'Seguir esperando' }).click()
  await expect(dialog(page)).toContainText('Esperando la transferencia')
})

test('writes the alias', async ({ page, request }) => {
  await request.put('/api/payments/settings', { data: { cashStepCents: 1000, transferAlias: '' } })
  await page.goto('/#/payments')
  const field = page.getByRole('textbox', { name: 'Alias, CBU o CVU' })
  await field.fill('corto')
  await field.press('Enter')
  await expect(field).toHaveAccessibleDescription(/6 a 20/)
  await field.fill(ALIAS)
  await field.press('Enter')
  await expect
    .poll(async () => (await (await request.get('/api/payments/settings')).json()).transferAlias)
    .toBe(ALIAS)
  // The other setting does not undo it.
  await page.getByText('$ 50', { exact: true }).click()
  await expect
    .poll(async () => (await request.get('/api/payments/settings')).json())
    .toEqual({ cashStepCents: 5000, transferAlias: ALIAS })
  await request.put('/api/payments/settings', { data: { cashStepCents: 1000, transferAlias: '' } })
})

test('connects an account, and shows what arrives', async ({ page }) => {
  let account = { isConnected: false, name: '' }
  await page.route('**/api/payments/account', async (route) => {
    const method = route.request().method()
    if (method === 'PUT' && route.request().postDataJSON().token !== 'APP_USR-bueno') {
      await route.fulfill({ status: 422, json: { error: { code: 'mercadopago_token', message: '' } } })
      return
    }
    if (method !== 'GET') account = { isConnected: method === 'PUT', name: 'KIOSCO' }
    if (method === 'DELETE') await route.fulfill({ status: 204 })
    else await route.fulfill({ json: account })
  })
  await page.route('**/api/payments/transfers', (route) =>
    route.fulfill({ json: { transfers: [{ ...transfer(), amountCents: 100 }] } }),
  )
  await page.goto('/#/payments')
  const token = page.getByRole('textbox', { name: 'Access Token' })
  await token.fill('la public key')
  await token.press('Enter')
  await expect(page.getByRole('alert')).toContainText('no acepta ese Access Token')
  await token.fill('APP_USR-bueno')
  await page.getByRole('button', { name: 'Conectar' }).click()
  await expect(page.getByText('Conectado con la cuenta KIOSCO')).toBeVisible()
  await expect(token).toHaveCount(0)
  await page.getByRole('button', { name: 'Ver las últimas transferencias' }).click()
  await expect(page.getByRole('list', { name: 'Últimas transferencias' })).toContainText('$ 1')

  await page.getByRole('button', { name: 'Desconectar' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Desconectar' }).click()
  await expect(token).toBeVisible()
})
