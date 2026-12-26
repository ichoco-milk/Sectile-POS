import { expect, test } from '@playwright/test'

test('shows its options and the real database status', async ({ page }) => {
  await page.goto('/')

  for (const name of ['Empezar a vender', 'Métodos de pago', 'Equipos', 'Inventario', 'Ventas', 'Facturación']) {
    await expect(page.getByRole('link', { name })).toBeVisible()
  }
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
})

test('reports a database failure, keeps the options and recovers on retry', async ({ page }) => {
  await page.route('/api/health', (route) =>
    route.fulfill({
      status: 503,
      json: { error: { code: 'database_unavailable', message: 'La base de datos no está disponible.' } },
    }),
  )
  await page.goto('/')
  await expect(page.getByRole('status')).toHaveText('Base de datos no disponible')
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()

  await page.unroute('/api/health')
  await page.getByRole('button', { name: 'Reintentar' }).click()
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
})

test('warns when the clock of the PC started again', async ({ page }) => {
  await page.clock.setFixedTime(new Date(2015, 0, 1, 9))
  await page.goto('/')
  await expect(page.getByText('La fecha de esta PC está mal: dice jueves, 1 de enero de 2015.')).toBeVisible()

  await page.clock.setFixedTime(new Date(2027, 0, 1, 9))
  await page.reload()
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
  await expect(page.getByText('La fecha de esta PC está mal')).toHaveCount(0)
})
