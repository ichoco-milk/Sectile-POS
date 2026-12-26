import type { Page } from '@playwright/test'

/**
 * Presses keys one by one at the pace of a person. As fast as a test can, characters out of
 * a field are taken for those of a barcode scanner: shared/keyboard/shortcuts.ts.
 */
export async function pressSlowly(page: Page, ...keys: string[]) {
  for (const key of keys) await page.keyboard.press(key, { delay: 80 })
}

/** Writes a code as a barcode scanner does, wherever the focus is. */
export async function scan(page: Page, code: string) {
  await page.keyboard.type(code, { delay: 5 })
  await page.keyboard.press('Enter')
}
