import type { Sale, SaleInput, SalesResponse } from '$contract'
import { getJson, request } from '$shared/api/client'

/** Returns a page of the sales of a day, which is today if it is empty. */
export const getSales = (day: string, page: number) =>
  getJson<SalesResponse>(`/api/sales?${new URLSearchParams({ day, page: String(page) })}`)

export const getSale = (id: string) => getJson<Sale>(`/api/sales/${id}`)

/**
 * Saves a sale. If the answer is lost, calling it again with the same ID is safe: it is saved
 * once, and returns the one that there is.
 */
export async function saveSale(id: string, input: SaleInput): Promise<Sale> {
  return (await request('PUT', `/api/sales/${id}`, input)).json()
}

/** Undoes a sale, and puts what it sold back in the stock. */
export async function cancelSale(id: string): Promise<void> {
  await request('POST', `/api/sales/${id}/cancel`)
}
