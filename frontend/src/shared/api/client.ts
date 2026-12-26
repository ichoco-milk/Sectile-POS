import type { ErrorCode, ErrorResponse } from '$contract'
import { damage } from './damage.svelte'

const TIMEOUT_MS = 5000

export class ApiError extends Error {
  /** `code` comes from the backend, or is `no_response` when none arrived. */
  constructor(readonly code: ErrorCode | 'no_response', message: string, options?: ErrorOptions) {
    super(message, options)
  }
}

/** Calls the backend. It throws an ApiError unless the response is a success. */
export async function request(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE',
  path: string,
  body?: unknown,
  timeoutMs = TIMEOUT_MS,
): Promise<Response> {
  let response: Response
  try {
    response = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(timeoutMs),
    })
  } catch (cause) {
    throw new ApiError('no_response', `${method} ${path}: ${cause}`, { cause })
  }
  if (!response.ok) {
    // Something other than our API may answer, such as a stopped dev server.
    const failure: Partial<ErrorResponse> | null = await response.json().catch(() => null)
    const error = failure?.error
    if (error?.code === 'database_damaged') damage.note()
    throw new ApiError(error?.code ?? 'no_response', `${method} ${path}: ${error?.message ?? response.status}`)
  }
  return response
}

export async function getJson<T>(path: string, timeoutMs?: number): Promise<T> {
  return (await request('GET', path, undefined, timeoutMs)).json()
}
