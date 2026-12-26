import type { PaymentSettings } from '$contract'
import { getJson, request } from '$shared/api/client'

export const getPaymentSettings = () => getJson<PaymentSettings>('/api/payments/settings')

export async function savePaymentSettings(settings: PaymentSettings): Promise<void> {
  await request('PUT', '/api/payments/settings', settings)
}
