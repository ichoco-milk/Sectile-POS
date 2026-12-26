import type { ErrorReport, LogsResponse, LogSource, ReportedError } from '$contract'
import { getJson, request } from '$shared/api/client'

export type LogFilter = { source: LogSource | 'all'; onlyErrors: boolean }

export function getLogs({ source, onlyErrors }: LogFilter): Promise<LogsResponse> {
  const query = new URLSearchParams()
  if (source !== 'all') query.set('source', source)
  if (onlyErrors) query.set('level', 'error')
  return getJson(`/api/logs?${query}`)
}

export async function clearLogs(): Promise<void> {
  await request('DELETE', '/api/logs')
}

export async function reportErrors(entries: ReportedError[]): Promise<void> {
  const report: ErrorReport = { entries }
  await request('POST', '/api/logs', report)
}
