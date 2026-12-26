import type {
  Invoice,
  InvoiceAccessResponse,
  InvoiceCertificateRequest,
  InvoiceCheckResponse,
  InvoiceCustomer,
  InvoiceOverview,
  InvoiceSettings,
  InvoicesResponse,
  InvoiceSummary,
  SaleInvoicesResponse,
} from '$contract'
import { getJson, request } from '$shared/api/client'

export type Environment = 'test' | 'production'

/** ARCA can be slow: more than what the backend waits for it. */
const CHECK_TIMEOUT_MS = 70_000

export const getInvoices = (page: number) => getJson<InvoicesResponse>(`/api/invoices?page=${page}`)

export const getOverview = () => getJson<InvoiceOverview>('/api/invoices/overview')

export const getInvoice = (id: string) => getJson<Invoice>(`/api/invoices/${id}`)

export async function getSaleInvoices(saleId: string): Promise<InvoiceSummary[]> {
  return (await getJson<SaleInvoicesResponse>(`/api/sales/${saleId}/invoices`)).invoices
}

/** Asks for the invoice of a sale. If it already has one, it is that one. */
export async function requestInvoice(saleId: string, customer: InvoiceCustomer): Promise<void> {
  await request('POST', `/api/sales/${saleId}/invoices`, customer)
}

export async function requestCredit(invoiceId: string): Promise<void> {
  await request('POST', `/api/invoices/${invoiceId}/credit`)
}

export async function discardInvoice(id: string): Promise<void> {
  await request('POST', `/api/invoices/${id}/discard`)
}

/** Sends those that are pending without waiting for the next try. */
export async function sendInvoices(): Promise<void> {
  await request('POST', '/api/invoices/send')
}

export const getInvoiceSettings = () => getJson<InvoiceSettings>('/api/invoices/settings')

export async function saveInvoiceSettings(settings: InvoiceSettings): Promise<void> {
  await request('PUT', '/api/invoices/settings', settings)
}

export const getAccess = () => getJson<InvoiceAccessResponse>('/api/invoices/access')

export async function chooseEnvironment(environment: Environment): Promise<void> {
  await request('PUT', '/api/invoices/access', { isTest: environment === 'test' })
}

/** Returns the file with which ARCA makes a certificate for this PC. */
export async function requestCertificate(environment: Environment): Promise<string> {
  const response = await request('POST', `/api/invoices/access/${environment}/request`)
  return ((await response.json()) as InvoiceCertificateRequest).content
}

export async function saveCertificate(environment: Environment, content: string): Promise<void> {
  await request('PUT', `/api/invoices/access/${environment}/certificate`, { content })
}

export async function savePointOfSale(environment: Environment, pointOfSale: number): Promise<void> {
  await request('PUT', `/api/invoices/access/${environment}/point`, { pointOfSale })
}

export async function checkAccess(environment: Environment): Promise<InvoiceCheckResponse> {
  return (await request('POST', `/api/invoices/access/${environment}/check`, undefined, CHECK_TIMEOUT_MS)).json()
}
