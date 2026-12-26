import { mkdtempSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect, test, type Page, type Route } from '@playwright/test'
import { createProduct, deleteEverything } from './backend'

let folder: string

test.beforeEach(async ({ request }) => {
  folder = mkdtempSync(join(tmpdir(), 'pos-copies-'))
  await deleteEverything(request)
})

test.afterEach(() => rmSync(folder, { recursive: true, force: true }))

const folderField = (page: Page) => page.getByRole('textbox', { name: 'Carpeta' })

/** Chooses the folder, which makes a copy, and waits for it. */
async function copyTo(page: Page, path: string) {
  await folderField(page).fill(path)
  await folderField(page).press('Enter')
  await expect(page.getByRole('status')).toContainText('Está todo copiado.')
}

test('copies the data to a folder, and recovers what was there', async ({ page, request }) => {
  await createProduct(request, 'Lápiz')
  await page.goto('/#/settings')
  await page.keyboard.press('Numpad4')
  await expect(page.getByRole('heading', { name: 'Copia de seguridad' })).toBeFocused()

  await copyTo(page, folder)
  const copies = page.getByRole('listitem')
  await expect(copies).toHaveCount(1)

  // Only the last one of each day is kept, so this makes it that of another day.
  const today = readdirSync(folder).find((name) => name.endsWith('.db'))!
  renameSync(join(folder, today), join(folder, today.replace(/\d{4}-\d{2}-\d{2}-\d{6}/, '2026-03-01-090000')))
  await createProduct(request, 'Goma')
  await page.reload()
  await expect(page.getByRole('status')).toContainText('Hay 1 cambio sin copiar.')
  await expect(folderField(page)).toHaveValue(folder)
  await page.getByRole('heading', { name: 'Copia de seguridad' }).focus()
  await page.keyboard.press('Numpad3')
  await expect(page.getByRole('status')).toContainText('Está todo copiado.')
  await expect(copies).toHaveCount(2)

  await copies.last().getByRole('button').click()
  await expect(page.getByRole('dialog', { name: /^¿Recuperar los datos del/ })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Inventario' })).toBeVisible()
  await expect(page.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('listitem')).toContainText('Lápiz')
})

test('says what is wrong with a folder or with a copy', async ({ page, request }) => {
  await createProduct(request, 'Lápiz')
  await page.goto('/#/settings/backup')
  await folderField(page).fill(join(folder, 'missing'))
  await folderField(page).press('Enter')
  await expect(folderField(page)).toHaveAccessibleDescription('No se encontró la carpeta')

  writeFileSync(join(folder, 'pos-CAJA2-2026-03-01-090000.db'), 'damaged')
  await copyTo(page, folder)
  await page.getByRole('button', { name: /CAJA2/ }).click()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog').getByRole('alert')).toHaveText('Esa copia está dañada o no es del POS')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('home warns until there is a copy', async ({ page, request }) => {
  await createProduct(request, 'Lápiz')
  await page.route('/api/backup', (route) =>
    route.fulfill({
      json: { folder: '', lastAt: null, pendingChanges: 1, isRunning: false, error: null, isSameDisk: false },
    }),
  )
  await page.goto('/')
  await expect(page.getByText('Tus datos no tienen copia de seguridad')).toBeVisible()
  await page.getByRole('link', { name: 'Resolver' }).click()

  await page.unroute('/api/backup')
  await page.reload()
  await copyTo(page, folder)
  await Promise.all([page.waitForResponse('/api/backup'), page.goto('/#/')])
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
  await expect(page.getByRole('link', { name: 'Resolver' })).toHaveCount(0)
})

test('finds the copies when the database is damaged', async ({ page, request }) => {
  await createProduct(request, 'Lápiz')
  await page.goto('/#/settings/backup')
  await copyTo(page, folder)

  const damaged = {
    status: 503,
    json: { error: { code: 'database_unavailable', message: 'The database cannot be used right now.' } },
  }
  await page.route('/api/health', (route) => route.fulfill(damaged))
  await page.route('/api/backup', (route) => route.fulfill(damaged))
  await page.goto('/#/')
  await page.getByRole('link', { name: 'Recuperar una copia' }).click()
  await expect(page.getByText('Base de datos no disponible')).toBeVisible()
  await folderField(page).fill(folder)
  await folderField(page).press('Enter')
  await page.getByRole('listitem').getByRole('button').click()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Inventario' })).toBeVisible()
  await expect(page.getByRole('listitem')).toContainText('Lápiz')
})

test('the dialog of Windows chooses the folder', async ({ page, request }) => {
  await createProduct(request, 'Lápiz')
  const DIALOGS = 5
  const cancelled = { status: 422, body: 'Dialog.OpenFile failed, error getting selection: cancelled by user' }
  let answer: Parameters<Route['fulfill']>[0] = cancelled
  await page.route('**/wails/runtime', (route) =>
    route.fulfill(route.request().postDataJSON().object === DIALOGS ? answer : { json: false }),
  )
  await page.addInitScript(() => {
    Object.assign(window, {
      _wails: { environment: { OS: 'windows' } },
      chrome: { webview: { postMessage() {}, addEventListener() {} } },
    })
  })
  const failures: Error[] = []
  page.on('pageerror', (error) => failures.push(error))
  await page.goto('/#/settings/backup')
  await expect(page.getByRole('status')).toBeVisible()

  await page.getByRole('button', { name: 'Elegir…' }).click()
  expect(readdirSync(folder)).toHaveLength(0)
  answer = { json: folder }
  await page.getByRole('button', { name: 'Elegir…' }).click()
  await expect(folderField(page)).toHaveValue(folder)
  await expect(page.getByRole('listitem')).toHaveCount(1)
  expect(failures).toHaveLength(0)
})

test('says how many photos are not beside the copy', async ({ page, request }) => {
  const image = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='
  await createProduct(request, 'Lápiz', { image })
  await page.goto('/#/settings/backup')
  await copyTo(page, folder)
  expect(readdirSync(join(folder, 'pos-photos'))).toHaveLength(1)

  // This PC has the photo, so it would not miss it.
  await page.route('/api/backup/restore', (route) => route.fulfill({ json: { missingPhotos: 1 } }))
  await page.getByRole('listitem').getByRole('button').click()
  await page.keyboard.press('Enter')
  await expect(page.getByText('1 producto quedó sin foto.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Copia de seguridad' })).toBeVisible()
})
