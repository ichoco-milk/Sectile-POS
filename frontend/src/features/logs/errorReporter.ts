import {
  MaxReportDetailsChars,
  MaxReportEntries,
  MaxReportMessageChars,
  type ReportedError,
} from '$contract'
import { ApiError } from '$shared/api/client'
import { reportErrors } from './api'

const MAX_PENDING = 100
const FIRST_RETRY_MS = 1000
const MAX_RETRY_MS = 60_000

const pending: ReportedError[] = []
let sending = false

/** Sends every uncaught error of the page to the log. Call once, at startup. */
export function reportUncaughtErrors() {
  window.addEventListener('error', (event) => report(event.error ?? event.message))
  window.addEventListener('unhandledrejection', (event) => report(event.reason))
}

/** Queues an error for the log. It never throws, and retries until it is delivered. */
export function report(error: unknown) {
  // When full, the oldest errors stay: they are the closest to the cause.
  if (pending.length >= MAX_PENDING) return
  pending.push({
    occurredAt: new Date().toISOString(),
    message: (String(error) || 'Unknown error').slice(0, MaxReportMessageChars),
    details: (error instanceof Error ? (error.stack ?? '') : '').slice(0, MaxReportDetailsChars),
  })
  if (!sending) void sendPending()
}

async function sendPending() {
  sending = true
  let retryMs = FIRST_RETRY_MS
  while (pending.length > 0) {
    const batch = pending.slice(0, MaxReportEntries)
    try {
      await reportErrors(batch)
      pending.splice(0, batch.length)
      retryMs = FIRST_RETRY_MS
    } catch (error) {
      if (error instanceof ApiError && error.code === 'invalid_request') {
        // Retrying would fail forever and block the errors behind it.
        console.error('The log rejected these errors', batch, error)
        pending.splice(0, batch.length)
        continue
      }
      await new Promise((resolve) => setTimeout(resolve, retryMs * (0.5 + Math.random() / 2)))
      retryMs = Math.min(retryMs * 2, MAX_RETRY_MS)
    }
  }
  sending = false
}
