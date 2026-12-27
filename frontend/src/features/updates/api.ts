import type { Update, UpdateResponse } from '$contract'
import { getJson, request } from '$shared/api/client'

/** GitHub may take longer than this PC. */
const CHECK_TIMEOUT_MS = 15_000

/** Enough for a slow connection, and for the user to answer to Windows. */
const INSTALL_TIMEOUT_MS = 15 * 60_000

export async function getUpdate(): Promise<Update | null> {
  return (await getJson<UpdateResponse>('/api/update', CHECK_TIMEOUT_MS)).update
}

/** Downloads the update and opens its installer, which waits until the app is closed. */
export async function installUpdate(): Promise<void> {
  await request('POST', '/api/update', undefined, INSTALL_TIMEOUT_MS)
}
