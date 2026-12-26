import { expect, test } from '@playwright/test'
import { createProduct, deleteEverything } from './backend'

test('reaches the logs from home and comes back', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('link', { name: 'Configuración' }).click()
  await expect(page.getByRole('heading', { name: 'Configuración' })).toBeFocused()
  await expect(page.getByRole('button', { name: 'Idioma' })).toContainText('Español')

  // They are not for everyone.
  await expect(page.getByRole('link', { name: 'Logs' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Modo desarrollador' }).click()
  await page.getByRole('link', { name: 'Logs' }).click()
  await expect(page.getByRole('heading', { name: 'Logs' })).toBeFocused()

  await page.getByRole('link', { name: 'Volver' }).click()
  await expect(page.getByRole('button', { name: 'Modo desarrollador' })).toContainText('Activado')
  await page.getByRole('link', { name: 'Volver' }).click()
  await expect(page.getByRole('link', { name: 'Empezar a vender' })).toBeVisible()
})

test('changes the theme and remembers it', async ({ page }) => {
  await page.goto('/#/settings')
  const background = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor)
  const light = await background()

  await page.getByRole('button', { name: 'Tema' }).click()
  const dark = await background()
  expect(dark).not.toBe(light)

  await page.reload()
  await expect(page.getByRole('button', { name: 'Tema' })).toContainText('Oscuro')
  expect(await background()).toBe(dark)
})

test('adds many example products and deletes them together', async ({ page, request }) => {
  await deleteEverything(request)
  await createProduct(request, 'Mío')
  await page.goto('/#/settings')
  await page.getByRole('button', { name: 'Modo desarrollador' }).click()

  await page.keyboard.press('Numpad2')
  await expect(page.getByRole('dialog', { name: '¿Agregar 500 productos de ejemplo?' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Página 1 de 21')).toBeVisible()

  await page.goto('/#/settings')
  await page.keyboard.press('Numpad3')
  await expect(page.getByRole('dialog', { name: '¿Borrar los productos de ejemplo?' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('listitem')).toContainText('Mío')
})
