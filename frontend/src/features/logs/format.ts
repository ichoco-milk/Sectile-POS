import type { LogEntry } from '$contract'

export const formatDetails = ({ details }: LogEntry) =>
  Object.entries(details ?? {})
    .map(([key, value]) => `${key}=${typeof value === 'string' ? value : JSON.stringify(value)}`)
    .join('  ')

/** One line per entry, to paste into a message. */
export const toPlainText = (entries: LogEntry[]) =>
  entries
    .map((entry) =>
      [entry.time, entry.level, entry.source, entry.message, formatDetails(entry)].filter(Boolean).join('  '),
    )
    .join('\n')
