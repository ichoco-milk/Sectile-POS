import type { ReceiptSettings, ReceiptSettingsResponse } from '$contract'
import { getJson, request } from '$shared/api/client'
import { imageIdsOf, readDesign } from './design'

/** Returns those of the shop, or those of the app if it has none. */
export async function getReceiptSettings(): Promise<ReceiptSettings> {
  const { design, images } = await getJson<ReceiptSettingsResponse>('/api/receipts/settings')
  return { design: readDesign(design), images }
}

export async function saveReceiptSettings({ design, images }: ReceiptSettings): Promise<void> {
  const used = imageIdsOf(design)
  const shown = Object.fromEntries(Object.entries(images).filter(([id]) => used.includes(id)))
  await request('PUT', '/api/receipts/settings', { design, images: shown })
}
