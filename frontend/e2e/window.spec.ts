import { expect, test, type Page } from '@playwright/test'

type Host = Window & { sent: string[] }

/** Makes the page believe that it is inside the window of the app, on Windows. */
async function insideAppWindow(page: Page) {
  const methods: number[] = []
  const titles: string[] = []
  await page.route('**/wails/runtime', async (route) => {
    const { method, args } = route.request().postDataJSON()
    if (args?.title) titles.push(args.title)
    else methods.push(method)
    await route.fulfill({ json: false })
  })
  await page.addInitScript(() => {
    const host = window as unknown as Host
    host.sent = []
    Object.assign(window, {
      _wails: { environment: { OS: 'windows' } },
      chrome: { webview: { postMessage: (message: string) => host.sent.push(message), addEventListener() {} } },
    })
  })
  return { methods, titles }
}

const drags = (page: Page) =>
  page.evaluate(() => (window as unknown as Host).sent.filter((message) => message === 'wails:drag').length)

async function drag(page: Page, name: string, role: 'heading' | 'link') {
  const { x, y, width, height } = (await page.getByRole(role, { name }).boundingBox())!
  await page.mouse.move(x + width / 2, y + height / 2)
  await page.mouse.down()
  await page.mouse.move(x + width / 2 + 20, y + height / 2)
  await page.mouse.up()
}

test('the title bar moves the window, and its buttons do not', async ({ page }) => {
  await insideAppWindow(page)
  await page.goto('/#/variables')
  await drag(page, 'Variables', 'heading')
  expect(await drags(page)).toBe(1)
  await drag(page, 'Volver', 'link')
  expect(await drags(page)).toBe(1)
})

test('has the buttons of a window', async ({ page }) => {
  const { methods } = await insideAppWindow(page)
  await page.goto('/#/variables')
  const callsAfter = async (act: () => Promise<void>) => {
    await expect.poll(() => methods.length).toBeGreaterThan(0)
    methods.length = 0
    await act()
    await expect.poll(() => methods.length).toBeGreaterThan(0)
    return methods[0]
  }
  const click = (name: string) => () => page.getByRole('button', { name, exact: true }).click()
  const maximize = await callsAfter(click('Maximizar'))
  const calls = [maximize, await callsAfter(click('Minimizar')), await callsAfter(click('Cerrar'))]
  expect(new Set(calls).size).toBe(3)
  // A double click on the bar maximizes it, as in any window.
  expect(await callsAfter(() => page.getByRole('heading', { name: 'Variables' }).dblclick())).toBe(maximize)
})

test('a browser keeps its own buttons', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Sectile POS' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Cerrar', exact: true })).toHaveCount(0)
})

test('the window is called as its screen, and the home screen has the logo of the theme', async ({ page }) => {
  const { titles } = await insideAppWindow(page)
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('/')
  const logo = page.getByRole('heading', { level: 1 }).getByRole('img', { name: 'Sectile POS' })
  await expect(logo).toBeVisible()
  await expect(page).toHaveTitle('Sectile POS')
  const source = await logo.getAttribute('src')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(logo).not.toHaveAttribute('src', source!)

  await page.getByRole('link', { name: 'Inventario' }).click()
  await expect(page).toHaveTitle('Inventario - Sectile POS')
  await page.goBack()
  await expect(page).toHaveTitle('Sectile POS')
  await page.getByRole('link', { name: 'Facturación' }).click()
  await expect(page).toHaveTitle('Facturación - Sectile POS')
  await expect
    .poll(() => titles)
    .toEqual(['Sectile POS', 'Inventario - Sectile POS', 'Sectile POS', 'Facturación - Sectile POS'])
})

test('everything fits in the title bar of the smallest window', async ({ page }) => {
  await insideAppWindow(page)
  // MinWidth and MinHeight in main.go.
  await page.setViewportSize({ width: 640, height: 480 })
  const screens = [
    '',
    'sell',
    'sales',
    'sales/sale',
    'sales/receipt',
    'invoices',
    'invoices/invoice',
    'invoices/settings',
    'payments',
    'inventory',
    'inventory/product',
    'inventory/separate',
    'inventory/excel',
    'inventory/deleted',
    'variables',
    'devices',
    'devices/merge',
    'review',
    'settings',
    'settings/backup',
    'settings/receipt',
    'settings/logs',
  ]
  for (const path of screens) {
    await page.goto(`/#/${path}`)
    const { overflow, right } = await page.getByRole('banner').evaluate((bar) => ({
      overflow: bar.scrollWidth - bar.clientWidth,
      right: bar.getBoundingClientRect().right,
    }))
    expect(overflow, path).toBe(0)
    expect(right, path).toBeLessThanOrEqual(640)
    // Nor is the title cut.
    const heading = page.getByRole('heading', { level: 1 })
    expect(await heading.evaluate((title) => title.scrollWidth - title.clientWidth), path).toBe(0)
  }
})

test('an icon says what it does, and holding Ctrl shows every key', async ({ page }) => {
  await page.goto('/#/variables')
  const add = page.getByRole('button', { name: 'Nueva variable' })
  const tip = add.locator('[data-tip]')
  const key = add.locator('[data-key-hint]')
  await expect(tip).toHaveCSS('opacity', '0')
  await add.hover()
  await expect(tip).toHaveCSS('opacity', '1')
  await expect(tip).toBeInViewport({ ratio: 1 })

  await expect(key).toBeHidden()
  await page.keyboard.down('Control')
  await expect(key).toBeVisible()
  await page.keyboard.up('Control')
  await expect(key).toBeHidden()
})
