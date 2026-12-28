import { expect, test, type Page } from '@playwright/test'
import type { Invoice, InvoiceAccessResponse, InvoiceOverview, InvoiceSummary, InvoicesResponse } from '../src/contract'
import { createProduct, deleteEverything } from './backend'
import { pressSlowly } from './keys'

// ARCA is never asked here. What it says is tested in internal/invoices and in internal/api.

const READY: InvoiceOverview = {
  isReady: true,
  isTest: false,
  pendingCount: 0,
  pendingSince: null,
  toCheckCount: 0,
  certificateEndsAt: '2099-01-01T12:00:00Z',
  problem: null,
}

const AUTHORIZED: InvoiceSummary = {
  id: 'one',
  saleId: 'sale',
  ticket: 'A-0001',
  isTest: false,
  letter: 'B',
  isCredit: false,
  number: '00005-00000012',
  requestedAt: '2026-12-25T15:00:00Z',
  receiver: '',
  totalCents: 1_210_000,
  status: 'authorized',
  needs: '',
  notes: [],
  canDiscard: false,
  deviceName: '',
  isHere: true,
}

const PAPER: Invoice = {
  ...AUTHORIZED,
  typeCode: '06',
  day: '2026-12-25',
  issuer: {
    condition: 'registered',
    cuit: '20123456786',
    name: 'Kiosco Ñandú',
    address: 'Mitre 1',
    grossIncome: '901-1',
    startedOn: '2020-03-01',
  },
  customer: { docType: 99, docNumber: 0, condition: 5, name: '', address: '' },
  items: [{ name: 'Yerba', quantity: 1, priceCents: 1_210_000, vatBasisPoints: 2100 }],
  netCents: 1_000_000,
  exemptCents: 0,
  vat: [{ basisPoints: 2100, netCents: 1_000_000, cents: 210_000 }],
  credited: '',
  cae: '70000000000012',
  caeDue: '2027-01-04',
  qr: { size: 21, path: 'M0 0h7v7h-7z' },
}

/** Answers what this PC would say after talking with ARCA. */
async function fakeInvoices(page: Page, overview: Partial<InvoiceOverview>, list: Partial<InvoicesResponse> = {}) {
  await page.route('**/api/invoices/overview', (route) => route.fulfill({ json: { ...READY, ...overview } }))
  await page.route(/\/api\/invoices(\?.*)?$/, (route) =>
    route.fulfill({ json: { toCheck: [], invoices: [], page: 1, pageCount: 1, ...list } }),
  )
}

/** Charges a sale of $ 12.100 and returns its ID. */
async function sell(page: Page): Promise<string> {
  await deleteEverything(page.request)
  const productId = await createProduct(page.request, 'Yerba', { formula: '12100', quantity: 5 })
  const id = crypto.randomUUID()
  await page.request.put(`/api/sales/${id}`, {
    data: {
      items: [{ productId, name: 'Yerba', quantity: 1, priceCents: 1_210_000 }],
      payments: [{ method: 'transfer', amountCents: 1_210_000 }],
    },
  })
  return id
}

test.beforeEach(({ page }) => {
  page.on('pageerror', (error) => {
    throw error
  })
})

test('opens from the home screen, and says how to start', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Facturación' })).toBeVisible()
  await pressSlowly(page, 'Numpad9')
  await expect(page.getByRole('heading', { name: 'Facturación' })).toBeVisible()
  await page.getByRole('link', { name: 'Prepararla' }).click()
  await expect(page.getByRole('heading', { name: 'Configurar la facturación' })).toBeVisible()
})

test('saves who invoices, and then lets this PC ask for its certificate', async ({ page }) => {
  await page.goto('/#/invoices/settings')
  await page.getByText('Monotributista', { exact: true }).click()
  const cuit = page.getByRole('textbox', { name: 'CUIT', exact: true })
  await cuit.fill('20-12345678-0')
  await page.getByRole('textbox', { name: 'Razón social' }).fill('Kiosco Ñandú')
  await page.getByLabel('Inicio actividad').fill('2020-03-01')
  await page.getByRole('textbox', { name: 'Domicilio' }).fill('Mitre 1')
  await page.getByRole('textbox', { name: 'Ingresos brutos' }).fill('901-1')
  await page.getByRole('button', { name: 'Guardar', exact: true }).click()
  await expect(cuit).toHaveAccessibleDescription(/No es un CUIT/)
  await expect(cuit).toBeFocused()
  await cuit.fill('20-12345678-6')
  await page.getByRole('button', { name: 'Guardar', exact: true }).click()
  await expect(page.getByText('Guardado', { exact: true })).toBeVisible()

  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Guardar el pedido' }).click()
  expect((await download).suggestedFilename()).toMatch(/\.csr$/)
  await page.locator('input[type=file]').setInputFiles({ name: 'a.crt', mimeType: 'text/plain', buffer: Buffer.from('nada') })
  await expect(page.getByText(/no es un certificado/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Probar la conexión' })).toBeDisabled()

  await cuit.fill('20-1')
  await page.keyboard.press('Escape')
  const question = page.getByRole('dialog', { name: '¿Salir sin guardar?' })
  await question.getByRole('button', { name: 'Salir' }).click()
  await expect(page.getByRole('heading', { name: 'Facturación' })).toBeVisible()
  await page.getByRole('link', { name: 'Prepararla' }).click()
  await expect(cuit).toHaveValue('20-12345678-6')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Facturación' })).toBeVisible()
})

test('asks before invoicing for real', async ({ page }) => {
  const access: InvoiceAccessResponse = {
    isTest: true,
    test: { certificateEndsAt: READY.certificateEndsAt, pointOfSale: 1 },
    production: { certificateEndsAt: null, pointOfSale: 0 },
  }
  await page.route('**/api/invoices/settings', (route) =>
    route.fulfill({ json: { ...PAPER.issuer, identifyFromCents: 1_000_000_000, defaultVatBasisPoints: 2100 } }),
  )
  await page.route('**/api/invoices/access', async (route) => {
    if (route.request().method() === 'PUT') {
      access.isTest = route.request().postDataJSON().isTest
      return route.fulfill({ status: 204 })
    }
    return route.fulfill({ json: access })
  })
  await page.route('**/api/invoices/access/test/check', (route) =>
    route.fulfill({ json: { problem: { code: 'arca_not_linked', detail: 'Sin relaciones' }, pointsOfSale: [] } }),
  )
  await page.goto('/#/invoices/settings')
  await page.getByRole('button', { name: 'Probar la conexión' }).click()
  await expect(page.getByText('ARCA dice: Sin relaciones')).toBeVisible()

  await page.getByText('De verdad', { exact: true }).click()
  const question = page.getByRole('dialog', { name: '¿Empezar a facturar de verdad?' })
  await question.getByRole('button', { name: 'Cancelar' }).click()
  await expect(page.getByRole('radio', { name: 'De prueba' })).toBeChecked()
  expect(access.isTest).toBe(true)
  await page.getByText('De verdad', { exact: true }).click()
  await question.getByRole('button', { name: 'Empezar' }).click()
  await expect(page.getByRole('radio', { name: 'De verdad' })).toBeChecked()
  expect(access.isTest).toBe(false)
})

test('invoices a sale for a customer with CUIT', async ({ page }) => {
  const saleId = await sell(page)
  await fakeInvoices(page, {})
  let invoices: InvoiceSummary[] = []
  let customer: unknown
  await page.route(`**/api/sales/${saleId}/invoices`, (route) => {
    if (route.request().method() === 'POST') {
      customer = route.request().postDataJSON()
      invoices = [{ ...AUTHORIZED, saleId, number: '', status: 'pending' }]
    } else if (invoices.length > 0) {
      invoices = [{ ...AUTHORIZED, saleId }]
    }
    return route.fulfill({ json: { invoices } })
  })
  await page.goto(`/#/sales/sale?sale=${saleId}`)
  await page.getByRole('button', { name: 'Ticket de ARCA' }).click()
  const dialog = page.getByRole('dialog', { name: 'Facturar' })
  await dialog.getByText('Con CUIT').click()
  await page.keyboard.press('Enter')
  const cuit = dialog.getByRole('textbox', { name: 'CUIT' })
  await expect(cuit).toBeFocused()
  await cuit.fill('30-50001091-2')
  await dialog.getByRole('textbox', { name: 'Nombre' }).fill('Una SA')
  await page.keyboard.press('Enter')
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('link', { name: /Factura B 00005-00000012/ })).toContainText('Autorizada')
  await expect(page.getByRole('button', { name: 'Ticket de ARCA' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Ver factura' })).toBeVisible()
  expect(customer).toEqual({ docType: 80, docNumber: 30500010912, condition: 1, name: 'Una SA', address: '' })
})

test('a cancelled sale asks for its credit note', async ({ page }) => {
  const saleId = await sell(page)
  await page.request.post(`/api/sales/${saleId}/cancel`)
  await fakeInvoices(page, {})
  let isCredited = false
  await page.route(`**/api/sales/${saleId}/invoices`, (route) =>
    route.fulfill({ json: { invoices: [{ ...AUTHORIZED, saleId, needs: isCredited ? '' : 'credit' }] } }),
  )
  await page.route('**/api/invoices/one/credit', (route) => {
    isCredited = true
    return route.fulfill({ status: 204 })
  })
  await page.goto(`/#/sales/sale?sale=${saleId}`)
  await expect(page.getByRole('link', { name: /Factura B/ })).toContainText('Falta la nota de crédito')
  await page.getByRole('button', { name: 'Hacer nota de crédito' }).click()
  await page.getByRole('button', { name: 'Hacerla' }).click()
  await expect(page.getByRole('button', { name: 'Hacer nota de crédito' })).toHaveCount(0)
  expect(isCredited).toBe(true)
})

test('lists the invoices, says what ARCA answers and sends them again', async ({ page }) => {
  const rejected: InvoiceSummary = { ...AUTHORIZED, id: 'two', number: '', status: 'rejected', needs: 'retry', notes: ['El DNI no existe'] }
  await fakeInvoices(
    page,
    { pendingCount: 1, pendingSince: '2026-12-25T15:00:00Z', toCheckCount: 1, problem: { code: 'arca_offline', detail: '' } },
    { toCheck: [rejected], invoices: [rejected, AUTHORIZED] },
  )
  let wasSent = false
  await page.route('**/api/invoices/send', (route) => {
    wasSent = true
    return route.fulfill({ status: 204 })
  })
  await page.route('**/api/invoices/two', (route) => route.fulfill({ json: { ...PAPER, ...rejected, cae: '', qr: null } }))
  await page.goto('/')
  await expect(page.getByText('Hay 1 factura para resolver.')).toBeVisible()
  await page.goto('/#/invoices')
  await expect(page.getByText('Hay 1 factura esperando a ARCA.')).toBeVisible()
  await page.keyboard.press('F2')
  await expect.poll(() => wasSent).toBe(true)
  await page.getByRole('link', { name: /ARCA la rechazó/ }).first().click()
  await expect(page.getByText('El DNI no existe')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Imprimir' })).toHaveCount(0)
})

test('an answer that comes late does not hide that it was authorized', async ({ page }) => {
  await fakeInvoices(page, {})
  const pending = { ...PAPER, status: 'pending', number: '', cae: '', qr: null }
  let answers = 0
  let sendLate = () => {}
  let isLateSent = false
  await page.route('**/api/invoices/one', async (route) => {
    answers++
    if (answers === 1) return route.fulfill({ json: pending })
    if (answers > 2) return route.fulfill({ json: PAPER })
    await new Promise<void>((resolve) => (sendLate = resolve))
    await route.fulfill({ json: pending })
    isLateSent = true
  })
  await page.goto('/#/invoices/invoice?invoice=one')
  const paper = page.getByRole('article')
  await expect(paper).toBeVisible()
  // Hiding it would be for an instant, until the next answer.
  await paper.evaluate((element) => (element.dataset.isSame = 'true'))
  sendLate()
  await expect.poll(() => isLateSent).toBe(true)
  await page.waitForTimeout(300)
  await expect(paper).toHaveAttribute('data-is-same', 'true')
})

test('prints only the paper, with what the law asks for', async ({ page }) => {
  await fakeInvoices(page, {})
  await page.route('**/api/invoices/one', (route) => route.fulfill({ json: PAPER }))
  await page.goto('/#/invoices/invoice?invoice=one')
  const paper = page.getByRole('article')
  for (const text of [
    'Kiosco Ñandú',
    '20-12345678-6',
    'Cód. 06',
    '00005-00000012',
    '25/12/2026',
    'A consumidor final',
    'Ley 27.743',
    '$ 2.100',
    '70000000000012',
    '04/01/2027',
  ]) {
    await expect(paper).toContainText(text)
  }
  await expect(paper.getByRole('img', { name: /Código QR/ })).toBeVisible()
  await page.emulateMedia({ media: 'print' })
  await expect(paper).toBeVisible()
  await expect(page.getByRole('banner')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Imprimir' })).toBeHidden()
})

test('explains ARCA and what each option does', async ({ page }) => {
  // The smallest window.
  await page.setViewportSize({ width: 640, height: 480 })
  for (const path of ['invoices', 'invoices/settings']) {
    await page.goto(`/#/${path}`)
    await page.getByRole('button', { name: 'Ayuda', exact: true }).click()
    const help = page.getByRole('dialog', { name: 'Ayuda de facturación' })
    await expect(help.getByRole('heading', { name: '¿Qué es ARCA?' })).toBeInViewport()
    await expect(help.getByRole('button', { name: 'Comprobar en ARCA' })).toBeInViewport()
    const last = help.getByText('Las de prueba no aparecen ahí')
    await expect(last).not.toBeInViewport()
    for (let i = 0; i < 40; i++) await page.keyboard.press('ArrowDown')
    await expect(last).toBeInViewport()
    await page.keyboard.press('Escape')
    await expect(help).toBeHidden()
    expect(page.url()).toContain(`#/${path}`)
  }
})
