import { expect, test, type Page } from '@playwright/test'
import { createProduct, deleteEverything } from './backend'
import { pressSlowly } from './keys'

const COLORS = { red: [255, 0, 0], green: [0, 128, 0], blue: [0, 0, 255], white: [255, 255, 255] }

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Recortar la foto' })
const photo = (page: Page) => page.getByRole('img', { name: 'Foto' })

/** Chooses a tall photo of three squares: red, green and blue. */
async function chooseTallPhoto(page: Page) {
  const url = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 300
    canvas.height = 900
    const context = canvas.getContext('2d')!
    ;['red', 'green', 'blue'].forEach((color, index) => {
      context.fillStyle = color
      context.fillRect(0, index * 300, 300, 300)
    })
    return canvas.toDataURL('image/png')
  })
  const buffer = Buffer.from(url.split(',')[1], 'base64')
  await page.locator('input[type=file]').setInputFiles({ name: 'alta.png', mimeType: 'image/png', buffer })
  await expect(dialog(page)).toBeVisible()
}

/** Which color is at a point of the saved photo, in parts of its side. */
async function colorAt(page: Page, x: number, y: number) {
  const pixel = await photo(page).evaluate(
    async (img: HTMLImageElement, [x, y]) => {
      await img.decode()
      const canvas = new OffscreenCanvas(img.naturalWidth, img.naturalHeight)
      const context = canvas.getContext('2d')!
      context.drawImage(img, 0, 0)
      return [...context.getImageData(x * img.naturalWidth, y * img.naturalHeight, 1, 1).data]
    },
    [x, y],
  )
  const isNear = (color: number[]) => color.every((value, index) => Math.abs(value - pixel[index]) < 20)
  return Object.entries(COLORS).find(([, color]) => isNear(color))?.[0] ?? pixel.join()
}

test.beforeEach(async ({ page, request }) => {
  await deleteEverything(request)
  await page.goto('/#/inventory/product')
})

test('crops a photo by dragging it', async ({ page }) => {
  await chooseTallPhoto(page)
  const { x, y, width } = (await dialog(page).locator('canvas').boundingBox())!
  await page.mouse.move(x + width / 2, y + width - 5)
  await page.mouse.down()
  // The photo follows the cursor, and stops at its end.
  await page.mouse.move(x + width / 2, y - 200, { steps: 4 })
  await page.mouse.move(x + width / 2, y - width, { steps: 4 })
  await page.mouse.up()
  await page.getByRole('button', { name: 'Usar foto' }).click()

  await expect(dialog(page)).toBeHidden()
  expect(await colorAt(page, 0.5, 0.05)).toBe('blue')
  expect(await colorAt(page, 0.5, 0.95)).toBe('blue')
})

test('crops it with the keyboard', async ({ page }) => {
  await chooseTallPhoto(page)
  await page.keyboard.press('Enter')
  expect(await colorAt(page, 0.5, 0.05)).toBe('green')
  expect(await colorAt(page, 0.5, 0.95)).toBe('green')

  await chooseTallPhoto(page)
  await pressSlowly(page, ...Array(25).fill('Numpad8'))
  await page.keyboard.press('Enter')
  expect(await colorAt(page, 0.5, 0.5)).toBe('blue')

  // From afar all of it fits, with margins.
  await chooseTallPhoto(page)
  await pressSlowly(page, ...Array(8).fill('-'))
  await page.keyboard.press('Enter')
  expect(await Promise.all([0.1, 0.5, 0.9].map((y) => colorAt(page, 0.5, y)))).toEqual(['red', 'green', 'blue'])
  expect(await colorAt(page, 0.05, 0.5)).toBe('white')
})

test('cancelling keeps the photo that there was', async ({ page }) => {
  await chooseTallPhoto(page)
  await page.keyboard.press('Enter')
  const before = await photo(page).getAttribute('src')
  await chooseTallPhoto(page)
  await page.keyboard.press('Numpad8')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()
  await expect(photo(page)).toHaveAttribute('src', before!)
  await expect(page.getByRole('heading', { name: 'Nuevo producto' })).toBeVisible()
})

test('fits in the smallest window', async ({ page }) => {
  await page.setViewportSize({ width: 640, height: 480 })
  await chooseTallPhoto(page)
  await expect(page.getByRole('button', { name: 'Usar foto' })).toBeInViewport({ ratio: 1 })
  const { overflow } = await dialog(page).evaluate((element) => ({
    overflow: element.scrollHeight - element.clientHeight,
  }))
  expect(overflow).toBeLessThanOrEqual(0)
})

test('a tall photo saved before does not stretch the form', async ({ page, request }) => {
  const image = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 100
    canvas.height = 400
    canvas.getContext('2d')!.fillRect(0, 0, 100, 400)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await page.goto(`/#/inventory/product?product=${await createProduct(request, 'Alta', { image })}`)
  await expect(photo(page)).toBeVisible()
  const { width, height } = (await photo(page).boundingBox())!
  expect(Math.abs(width - height)).toBeLessThan(1)
})
