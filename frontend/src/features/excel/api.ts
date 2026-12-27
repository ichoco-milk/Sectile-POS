import type { ExcelImportResult, ExcelInput, ExcelPreview } from '$contract'
import { ApiError, request } from '$shared/api/client'

/** More than what the backend gives to thousands of products. */
const EXCEL_TIMEOUT_MS = 70_000
/** What the backend accepts. */
const MAX_FILE_BYTES = 20 * 1024 * 1024

const getFile = async (path: string): Promise<Blob> => (await request('GET', path, undefined, EXCEL_TIMEOUT_MS)).blob()

/** Returns an .xlsx with every product, and with the variables. */
export const exportProducts = () => getFile('/api/excel/products')

/** Returns an .xlsx with the sales from one day to another, both included. They are as in "2026-12-25". */
export const exportSales = (first: string, last: string) =>
  getFile(`/api/excel/sales?${new URLSearchParams({ first, last })}`)

/** Says what importing a file does, without saving anything. */
export async function previewImport(input: ExcelInput): Promise<ExcelPreview> {
  return (await request('POST', '/api/excel/products/preview', input, EXCEL_TIMEOUT_MS)).json()
}

/** Does what the preview with that digest says, all or nothing. */
export async function importProducts(input: ExcelInput, digest: string): Promise<ExcelImportResult> {
  return (await request('POST', '/api/excel/products/import', { ...input, digest }, EXCEL_TIMEOUT_MS)).json()
}

/** Reads a file in base64. */
export async function readFile(file: File): Promise<string> {
  if (file.size > MAX_FILE_BYTES) throw new ApiError('excel_too_large', `${file.size} bytes`)
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    // It is a data URL, whose content goes after the comma. An empty file has none.
    reader.onload = () => resolve((reader.result as string).split(',')[1] ?? '')
    // Such as when it is a file of a pen drive that is no longer there.
    reader.onerror = () => reject(new ApiError('excel_invalid', `${reader.error}`, { cause: reader.error }))
    reader.readAsDataURL(file)
  })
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
