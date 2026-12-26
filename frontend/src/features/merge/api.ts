import type { MergeInput, MergeResponse, MergeResult } from '$contract'
import { getJson, request } from '$shared/api/client'

/** All that the other PC has may take minutes to arrive. */
const TIMEOUT_MS = 10 * 60_000

/** Returns how this PC and the one that is being linked would be together. */
export const getMerge = () => getJson<MergeResponse>('/api/network/merge', TIMEOUT_MS)

/** Links both PCs, with the products of both. */
export async function merge(input: MergeInput): Promise<MergeResult> {
  return (await request('POST', '/api/network/merge', input, TIMEOUT_MS)).json()
}
