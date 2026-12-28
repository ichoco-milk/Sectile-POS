export const paths = {
  home: '/',
  sell: '/sell',
  sales: '/sales',
  sale: '/sales/sale',
  receipt: '/sales/receipt',
  invoices: '/invoices',
  invoice: '/invoices/invoice',
  invoiceSettings: '/invoices/settings',
  payments: '/payments',
  inventory: '/inventory',
  product: '/inventory/product',
  separate: '/inventory/separate',
  excel: '/inventory/excel',
  deletedProducts: '/inventory/deleted',
  variables: '/variables',
  devices: '/devices',
  merge: '/devices/merge',
  review: '/review',
  settings: '/settings',
  backup: '/settings/backup',
  receiptSettings: '/settings/receipt',
  logs: '/settings/logs',
}

/** Builds the link to a screen, with its shareable state if it has any. Empty texts are left out. */
export function hrefTo(path: string, params: Record<string, string | number> = {}): string {
  const query = new URLSearchParams(
    Object.entries(params)
      .filter(([, value]) => value !== '')
      .map(([key, value]) => [key, String(value)]),
  )
  return query.size > 0 ? `#${path}?${query}` : `#${path}`
}
