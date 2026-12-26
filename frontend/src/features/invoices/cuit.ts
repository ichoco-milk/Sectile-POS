const WEIGHTS = [5, 4, 3, 2, 7, 6, 5, 4, 3, 2, 1]

/** Reads a CUIT, with or without hyphens. It returns nothing if it is not one, as internal/invoices/settings.go. */
export function parseCuit(text: string): string | undefined {
  const digits = text.replace(/[\s.-]/g, '')
  if (!/^\d{11}$/.test(digits)) return undefined
  const sum = WEIGHTS.reduce((total, weight, index) => total + weight * Number(digits[index]), 0)
  return sum % 11 === 0 ? digits : undefined
}

/** Writes it as in "20-12345678-6". */
export const formatCuit = (cuit: string | number) => String(cuit).replace(/^(\d{2})(\d{8})(\d)$/, '$1-$2-$3')
