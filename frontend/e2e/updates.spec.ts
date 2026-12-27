import { expect, test, type Page } from '@playwright/test'

const pageUrl = 'https://github.com/ichoco-milk/Sectile-POS/releases/tag/v9.9.0'

async function fakeUpdate(page: Page, canInstall = true) {
  await page.route('**/api/update', (route) =>
    route.fulfill({ json: { update: { version: '9.9.0', pageUrl, canInstall } } }),
  )
}

const toast = (page: Page) => page.getByRole('region', { name: 'Hay una versión nueva: 9.9.0' })

test('says nothing without a newer version', async ({ page }) => {
  const checked = page.waitForResponse('**/api/update')
  await page.goto('/')
  expect(await (await checked).json()).toEqual({ update: null })
  await expect(page.getByText('Hay una versión nueva')).toHaveCount(0)
})

test('offers a newer version, and leaves it for later until the app is opened again', async ({ page }) => {
  await fakeUpdate(page)
  await page.goto('/')
  await expect(toast(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(toast(page)).toHaveCount(0)

  // Coming back to the home screen is not opening the app.
  await page.getByRole('link', { name: 'Inventario' }).click()
  await page.goBack()
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
  await expect(toast(page)).toHaveCount(0)
  await page.reload()
  await expect(toast(page)).toBeVisible()
})

test('shows the changes in GitHub', async ({ page, context }) => {
  await context.route('https://github.com/**', (route) => route.fulfill({ body: 'changes' }))
  await fakeUpdate(page)
  await page.goto('/')
  const opened = context.waitForEvent('page')
  await toast(page).getByRole('button', { name: 'Ver cambios' }).click()
  await expect(await opened).toHaveURL(pageUrl)
})

test('installs it only after asking, and says why it could not', async ({ page }) => {
  await fakeUpdate(page)
  await page.goto('/')
  await expect(toast(page)).toBeVisible()
  let answer = () => {}
  const isAnswered = new Promise<void>((resolve) => (answer = resolve))
  let installs = 0
  await page.route('**/api/update', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    installs++
    await isAnswered
    await route.fulfill({ status: 409, json: { error: { code: 'update_refused', message: '' } } })
  })

  await page.keyboard.press('F6')
  const dialog = page.getByRole('dialog', { name: '¿Actualizar a la versión 9.9.0?' })
  await expect(dialog).toBeVisible()
  expect(installs).toBe(0)
  await page.keyboard.press('Enter')
  await expect(dialog.getByRole('progressbar')).toBeVisible()
  answer()
  await expect(dialog.getByText('Windows no tuvo tu permiso, así que no cambió nada')).toBeVisible()
  expect(installs).toBe(1)
})

test('the portable version only leads to GitHub', async ({ page }) => {
  await fakeUpdate(page, false)
  await page.goto('/')
  await expect(toast(page).getByRole('button', { name: 'Ver cambios' })).toBeVisible()
  await expect(toast(page).getByRole('button', { name: 'Actualizar ahora' })).toHaveCount(0)
})

test('fits in the smallest window', async ({ page }) => {
  await page.setViewportSize({ width: 640, height: 480 })
  await fakeUpdate(page)
  await page.goto('/')
  await expect(toast(page)).toBeInViewport({ ratio: 1 })
})
