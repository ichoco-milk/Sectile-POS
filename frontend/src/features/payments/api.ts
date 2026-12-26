import type { PaymentAccount, PaymentSettings, RecentTransfersResponse, Transfer, TransferSearchResponse } from '$contract'
import { getJson, request } from '$shared/api/client'

/** More than what the backend waits for Mercado Pago, which it asks twice to connect. */
const REMOTE_TIMEOUT_MS = 18_000

export const getPaymentSettings = () => getJson<PaymentSettings>('/api/payments/settings')

export async function savePaymentSettings(settings: PaymentSettings): Promise<void> {
  await request('PUT', '/api/payments/settings', settings)
}

export const getPaymentAccount = () => getJson<PaymentAccount>('/api/payments/account')

/** Connects this PC with an account of Mercado Pago, if its token works. */
export async function connectPayments(token: string): Promise<PaymentAccount> {
  return (await request('PUT', '/api/payments/account', { token }, REMOTE_TIMEOUT_MS)).json()
}

export async function disconnectPayments(): Promise<void> {
  await request('DELETE', '/api/payments/account')
}

/** Returns the last transfers that arrived to the account, whatever they paid. */
export async function getRecentTransfers(): Promise<Transfer[]> {
  return (await getJson<RecentTransfersResponse>('/api/payments/transfers', REMOTE_TIMEOUT_MS)).transfers
}

/** Looks for the transfer of a customer. `since` is what the first search returned. */
export function findTransfer(amountCents: number, since?: string): Promise<TransferSearchResponse> {
  const params = new URLSearchParams({ amount: String(amountCents), ...(since && { since }) })
  return getJson(`/api/payments/transfers/search?${params}`, REMOTE_TIMEOUT_MS)
}
