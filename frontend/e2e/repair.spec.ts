import { existsSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, type Route } from '@playwright/test'
import { createProduct } from './backend'
import { linkPCs, test, waitUntilShared, type PC } from './pcs'

const PAGE_BYTES = 4096

/** Turns a PC off, and on again after losing those parts of its database. */
async function damage(pc: PC, findPages: (content: Buffer) => number[]) {
  await pc.turnOff()
  const path = join(pc.dir, 'pos.db')
  // Windows ends the app before it closes the database, which leaves the last changes in another file.
  const database = new DatabaseSync(path)
  database.exec('PRAGMA wal_checkpoint(TRUNCATE)')
  database.close()
  const content = readFileSync(path)
  for (const page of findPages(content)) content.fill(0, page * PAGE_BYTES, (page + 1) * PAGE_BYTES)
  writeFileSync(path, content)
  await pc.turnOn()
}

test('repairs a damaged database', async ({ page, first }) => {
  await createProduct(first.request, 'Lápiz')
  // Without the first part, nothing says where the others are.
  await damage(first, () => [0])

  await page.goto('/')
  await expect(page.getByText('Una parte de los datos de esta PC está dañada')).toBeVisible()
  await page.getByRole('link', { name: 'Resolver' }).click()
  await expect(page.getByRole('heading', { name: 'Copia de seguridad' })).toBeFocused()
  await page.keyboard.press('Numpad9')
  const dialog = page.getByRole('dialog', { name: '¿Reparar los datos de esta PC?' })
  await expect(dialog).toBeVisible()

  // With a lot of data it takes minutes. Until it ends there is nothing to press, nor a way to close it.
  let end: (route: Route) => Promise<void> = (route) => route.abort()
  const isEnding = Promise.withResolvers<void>()
  await page.route('**/api/backup/repair', async (route) => {
    await isEnding.promise
    await end(route)
  })
  await page.keyboard.press('Enter')
  await expect(dialog).toContainText('Reparando.')
  await expect(dialog.getByRole('button')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await expect(dialog).toBeVisible()
  isEnding.resolve()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Reparar' })).toBeFocused()

  end = (route) => route.continue()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Los datos están reparados' })).toBeVisible()
  await expect(page.getByText('Se recuperó todo.')).toBeVisible()
  await expect(page.getByText('Tus datos no tienen copia de seguridad')).toHaveCount(0)

  await page.goto('/#/inventory')
  await expect(page.getByRole('listitem')).toContainText('Lápiz')
  await page.goto('/#/')
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
  await expect(page.getByText('Una parte de los datos de esta PC está dañada')).toHaveCount(0)
})

test('gets from another PC what cannot be read', async ({ page, first, second }) => {
  // The first PC does not find the second one, so it waits twice for the second one to call again.
  test.slow()
  // So many do not fit in one page of the file.
  for (let i = 1; i <= 30; i++) await createProduct(first.request, `Goma ${i}`)
  await linkPCs(first, second)
  await createProduct(second.request, 'Lápiz')
  await waitUntilShared(first, second)
  const loseEventsWith = (text: string) =>
    damage(first, (content) => {
      const pages = Array.from({ length: content.length / PAGE_BYTES }, (_, page) => page)
      return [0, ...pages.filter((page) => content.subarray(page * PAGE_BYTES, (page + 1) * PAGE_BYTES).includes(text))]
    })
  const repair = async () => {
    await page.goto('/#/settings/backup')
    await page.reload()
    await page.getByRole('button', { name: 'Reparar' }).click()
    await page.keyboard.press('Enter')
  }
  const checkAllIsBack = async () => {
    await waitUntilShared(first, second)
    await page.goto('/#/inventory?search=lapiz')
    await expect(page.getByRole('listitem')).toHaveText(/Lápiz/)
    await page.goto('/#/inventory?search=goma')
    await expect(page.getByRole('listitem').first()).toContainText('Goma')
  }

  await loseEventsWith('"value":"Lápiz"')
  await repair()
  await expect(page.getByText(/^No se pudieron leer \d+ cambios\. Si otra PC los tiene, vuelven solos/)).toBeVisible()
  await checkAllIsBack()

  await loseEventsWith('"changes":')
  await repair()
  await expect(page.getByRole('heading', { name: 'No se pudo leer nada' })).toBeVisible()
  await expect(page.getByText('Lo que tienen las otras PCs vuelve solo cuando se conectan.')).toBeVisible()
  await checkAllIsBack()
})

test('says that the file with the data is gone, and starts over only if the user wants', async ({ page, first }) => {
  await createProduct(first.request, 'Lápiz')
  await first.turnOff()
  for (const name of ['pos.db', 'pos.db-wal', 'pos.db-shm']) rmSync(join(first.dir, name), { force: true })
  await first.turnOn()

  await page.goto('/')
  await expect(page.getByRole('status')).toContainText('No se encuentra el archivo con tus datos')
  await expect(page.getByRole('link', { name: 'Recuperar una copia' })).toBeVisible()
  expect(existsSync(join(first.dir, 'pos.db'))).toBe(false)

  await page.getByRole('button', { name: 'Empezar de cero' }).click()
  const dialog = page.getByRole('dialog', { name: '¿Empezar sin los datos que tenías?' })
  await dialog.getByRole('button', { name: 'Empezar de cero' }).click()
  await expect(page.getByRole('status')).toHaveText('Base de datos lista')
  expect((await first.request.get('/api/products')).status()).toBe(200)
})

test('asks for an update when a newer version made the data', async ({ page, first }) => {
  await first.turnOff()
  const database = new DatabaseSync(join(first.dir, 'pos.db'))
  database.exec('PRAGMA user_version = 9999')
  database.close()
  await first.turnOn()

  await page.goto('/')
  await expect(page.getByRole('status')).toContainText('Estos datos son de una versión más nueva del programa')
  await expect(page.getByRole('button', { name: 'Reintentar' })).toBeVisible()
  // An older copy would only lose what came after it.
  await expect(page.getByRole('link', { name: 'Recuperar una copia' })).toHaveCount(0)
})
