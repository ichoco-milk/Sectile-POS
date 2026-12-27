/** How what is exported is divided in files. Without anything, it is one. */
export type Split = { rowsPerFile?: number; byMonth?: boolean }

export type SplitKind = 'one' | 'month' | 'rows'

/** What the backend accepts. More does not fit in a sheet of Excel. */
const MIN_ROWS = 100
const MAX_ROWS = 1_048_575

/** Returns undefined if what was written is not a number of rows that a file can have. */
export function readSplit(kind: SplitKind, rows: string): Split | undefined {
  if (kind === 'one') return {}
  if (kind === 'month') return { byMonth: true }
  // People write 50.000.
  const digits = rows.replace(/[.\s]/g, '')
  const rowsPerFile = Number(digits)
  return /^\d+$/.test(digits) && rowsPerFile >= MIN_ROWS && rowsPerFile <= MAX_ROWS ? { rowsPerFile } : undefined
}
