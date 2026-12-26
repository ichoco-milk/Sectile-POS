import { expect, test, type Page } from '@playwright/test'
import { deleteEverything } from './backend'

// The browser pretends to have two cameras.
test.use({
  permissions: ['camera'],
  launchOptions: {
    args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream=device-count=2'],
  },
})

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Poné el producto en este recuadro' })
const photo = (page: Page) => page.getByRole('img', { name: 'Foto' })
const isLive = (page: Page) =>
  page.locator('video').evaluate((video: HTMLVideoElement) => video.videoWidth > 0 && video.srcObject !== null)

test.beforeEach(({ request }) => deleteEverything(request))

test('takes the photo of a product in two clicks', async ({ page }) => {
  await page.goto('/#/inventory/product')
  await page.getByRole('button', { name: 'Cámara' }).click()
  await expect(dialog(page)).toBeVisible()
  await expect.poll(() => isLive(page)).toBe(true)
  await page.getByRole('button', { name: 'Sacar foto' }).click()

  await expect(dialog(page)).toBeHidden()
  await expect(photo(page)).toBeVisible()
  const size = await photo(page).evaluate((img: HTMLImageElement) => [img.naturalWidth, img.naturalHeight])
  expect(size).toEqual([512, 512])
  // The light of the camera goes off.
  expect(await isLive(page)).toBe(false)
})

test('takes it from the numpad, and goes back to where the user was', async ({ page }) => {
  await page.goto('/#/inventory/product')
  const name = page.getByRole('textbox', { name: 'Nombre' })
  await name.fill('Goma')
  await page.keyboard.press('Control+Numpad1')
  await expect.poll(() => isLive(page)).toBe(true)
  await page.keyboard.press('Numpad0')
  await expect(dialog(page)).toBeHidden()
  await expect(photo(page)).toHaveCount(0)
  expect(await isLive(page)).toBe(false)

  await page.keyboard.press('Control+Numpad1')
  await expect.poll(() => isLive(page)).toBe(true)
  await page.keyboard.press('Enter')
  await expect(photo(page)).toBeVisible()
  await expect(name).toBeFocused()
})

test('remembers which camera to use', async ({ page }) => {
  const used = () =>
    page.locator('video').evaluate((video: HTMLVideoElement) => {
      const stream = video.srcObject as MediaStream | null
      return stream?.getVideoTracks()[0].getSettings().deviceId
    })
  await page.goto('/#/inventory/product')
  await page.getByRole('button', { name: 'Cámara' }).click()
  await expect(page.getByRole('button', { name: 'Otra cámara' })).toBeVisible()
  await expect.poll(() => isLive(page)).toBe(true)
  const first = await used()
  await page.keyboard.press('Numpad4')
  await expect.poll(async () => ![first, undefined].includes(await used())).toBe(true)
  const second = await used()

  await page.reload()
  await page.getByRole('button', { name: 'Cámara' }).click()
  await expect.poll(used).toBe(second)

  // If it was unplugged, any other one will do.
  await page.evaluate(() => localStorage.setItem('pos.camera', 'gone'))
  await page.reload()
  await page.getByRole('button', { name: 'Cámara' }).click()
  await expect.poll(used).toBe(first)
})

test('explains why there is no camera', async ({ page }) => {
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException('', 'NotFoundError'))
    navigator.mediaDevices.enumerateDevices = () => Promise.resolve([])
  })
  await page.setViewportSize({ width: 640, height: 480 })
  await page.goto('/#/inventory/product')
  await page.getByRole('button', { name: 'Cámara' }).click()
  await expect(page.getByRole('alert')).toHaveText('No hay ninguna cámara conectada.')
  await expect(page.getByRole('button', { name: 'Sacar foto' })).toBeInViewport({ ratio: 1 })
  await page.keyboard.press('Enter')
  await expect(dialog(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('heading', { name: 'Nuevo producto' })).toBeVisible()
})
