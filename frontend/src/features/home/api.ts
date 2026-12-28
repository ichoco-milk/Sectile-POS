import type { HealthResponse } from '$contract'
import { getJson, request } from '$shared/api/client'

export const getHealth = () => getJson<HealthResponse>('/api/health')

/** Goes on with nothing, after losing the file with the data. */
export async function startOver(): Promise<void> {
  await request('POST', '/api/database/start-over', undefined, 30_000)
}
