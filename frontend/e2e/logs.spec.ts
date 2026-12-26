import { expect, test, type Page } from '@playwright/test'

const throwInPage = (page: Page, message: string) =>
  page.evaluate((text) => {
    setTimeout(() => {
      throw new Error(text)
    })
  }, message)

const reportSent = (page: Page) =>
  page.waitForResponse((response) => response.request().method() === 'POST' && response.ok())

test('logs frontend errors, filters them and clears everything', async ({ page }) => {
  await page.goto('/#/settings/logs')
  const sent = reportSent(page)
  await throwInPage(page, 'broken button')
  await sent

  await page.getByRole('button', { name: 'Actualizar' }).click()
  await expect(page.getByText('Error: broken button').first()).toBeVisible()
  await page.getByText('Backend', { exact: true }).first().click()
  await expect(page.getByText('Error: broken button')).toHaveCount(0)

  await page.getByRole('button', { name: 'Limpiar' }).click()
  await page.getByRole('button', { name: 'Cancelar' }).click()
  await expect(page.getByRole('dialog')).toBeHidden()

  await page.getByRole('button', { name: 'Limpiar' }).click()
  await page.getByRole('button', { name: 'Borrar todo' }).click()
  await expect(page.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('listitem')).toContainText('logs cleared')
})

test('delivers an error once the backend is back', async ({ page }) => {
  await page.goto('/')
  await page.route('/api/logs', (route) => route.abort())
  const failed = page.waitForEvent('requestfailed')
  await throwInPage(page, 'while offline')
  await failed

  const sent = reportSent(page)
  await page.unroute('/api/logs')
  await sent
  await page.goto('/#/settings/logs')
  await expect(page.getByText('Error: while offline').first()).toBeVisible()
})

test('shows when the logs cannot be read', async ({ page }) => {
  await page.route('/api/logs?*', (route) =>
    route.fulfill({ status: 503, json: { error: { code: 'logs_unavailable', message: '' } } }),
  )
  await page.goto('/#/settings/logs')
  await expect(page.getByRole('alert')).toHaveText('No se pudo acceder a los logs')
})
