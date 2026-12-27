import type { ErrorCode, ErrorResponse } from '$contract'
import { damage } from './damage.svelte'

const TIMEOUT_MS = 5000

export class ApiError extends Error {
  /** `code` comes from the backend, or is `no_response` when none arrived. */
  constructor(readonly code: ErrorCode | 'no_response', message: string, options?: ErrorOptions) {
    super(message, options)
  }
}

/**
 * Calls the backend. A body is sent as JSON, unless it is the content of a file. The signal gives up before the time is
 * over. It throws an ApiError unless the response is a success.
 */
export async function request(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE',
  path: string,
  body?: unknown,
  timeoutMs = TIMEOUT_MS,
  signal?: AbortSignal,
): Promise<Response> {
  const isFile = body instanceof ArrayBuffer
  const timeout = AbortSignal.timeout(timeoutMs)
  let response: Response
  try {
    response = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': isFile ? 'application/octet-stream' : 'application/json' },
      body: body === undefined || isFile ? body : JSON.stringify(body),
      signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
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
