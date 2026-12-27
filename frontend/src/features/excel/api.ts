import type { ExcelImportResult, ExcelInput, ExcelPreview, ExcelUpload, ExcelUploadResponse } from '$contract'
import { ApiError, request } from '$shared/api/client'
import type { Split } from './split'

/** More than what the backend gives to what reads or writes everything. */
const EXCEL_TIMEOUT_MS = 11 * 60_000
/** What the backend accepts. */
const MAX_FILE_BYTES = 50 * 1024 * 1024

/** What the backend exported, and how its name ends. Several files come in a .zip. */
export type Exported = { content: Blob; extension: '.xlsx' | '.zip' }

async function getFile(path: string, params: Record<string, string>, signal: AbortSignal): Promise<Exported> {
  const response = await request('GET', `${path}?${new URLSearchParams(params)}`, undefined, EXCEL_TIMEOUT_MS, signal)
  const isZip = response.headers.get('Content-Type') === 'application/zip'
  return { content: await response.blob(), extension: isZip ? '.zip' : '.xlsx' }
}

const splitParams = ({ rowsPerFile, byMonth }: Split): Record<string, string> => ({
  ...(rowsPerFile && { rowsPerFile: String(rowsPerFile) }),
  ...(byMonth && { byMonth: 'true' }),
})

/** Returns every product, and the variables in each file. */
export const exportProducts = (split: Split, signal: AbortSignal) =>
  getFile('/api/excel/products', splitParams(split), signal)

/** Returns the sales from one day to another, both included. They are as in "2026-12-25". */
export const exportSales = (first: string, last: string, split: Split, signal: AbortSignal) =>
  getFile('/api/excel/sales', { first, last, ...splitParams(split) }, signal)

/** Leaves a file in the backend to import it. A .zip with several gives one for each. */
export async function uploadFile(file: File): Promise<ExcelUpload[]> {
  if (file.size > MAX_FILE_BYTES) throw new ApiError('excel_too_large', `${file.size} bytes`)
  // WebView2 does not give the backend a body that is a File.
  const content = await file.arrayBuffer().catch((cause: unknown) => {
    // Such as when it is a file of a pen drive that is no longer there.
    throw new ApiError('excel_invalid', `${cause}`, { cause })
  })
  const path = `/api/excel/uploads?${new URLSearchParams({ name: file.name })}`
  const { files }: ExcelUploadResponse = await (await request('POST', path, content, EXCEL_TIMEOUT_MS)).json()
  return files
}

/** Deletes files that are not needed anymore. If it fails, the backend does it later by itself. */
export function deleteUploads(files: ExcelUpload[]) {
  for (const { id } of files) request('DELETE', `/api/excel/uploads/${id}`).catch(() => {})
}

/** Says what importing some files does, without saving anything. */
export async function previewImport(input: ExcelInput): Promise<ExcelPreview> {
  return (await request('POST', '/api/excel/products/preview', input, EXCEL_TIMEOUT_MS)).json()
}

/** Does what the preview with that digest says, all or nothing. */
export async function importProducts(input: ExcelInput, digest: string): Promise<ExcelImportResult> {
  return (await request('POST', '/api/excel/products/import', { ...input, digest }, EXCEL_TIMEOUT_MS)).json()
}

/** Leaves a file in the folder of downloads. */
export function saveFile(content: Blob, name: string) {
  const url = URL.createObjectURL(content)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  URL.revokeObjectURL(url)
}
