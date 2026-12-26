import type { FormulaErrorCode } from '$contract'

const formulaErrors: Record<FormulaErrorCode, (text: string) => string> = {
  empty: () => 'Falta completarlo',
  unexpected: (text) => `No se entiende «${text}»`,
  invalid_number: (text) => `«${text}» no es un número válido`,
  unknown_variable: (text) => `No existe la variable ${text}`,
  missing_operator: (text) => `Falta + o − antes de «${text}»`,
  missing_term: (text) => `Falta algo después de «${text}»`,
  too_long: () => 'Es demasiado larga',
  cycle: () => 'La variable termina usándose a sí misma',
  needs_cost: () => 'Falta el costo de compra',
  negative: () => 'El precio da menos que cero',
  too_large: () => 'El precio es demasiado grande',
}

export const variables = {
  title: 'Variables',
  add: 'Nueva variable',
  edit: 'Editar variable',
  empty: 'Todavía no hay variables.',
  name: 'Nombre',
  value: 'Valor',
  invalidName: 'Solo letras, números y _, sin empezar con un número',
  isTax: 'Es un impuesto: no cuenta como ganancia',
  formulaHint: 'Números, %, + y −. Con F4 ves las variables.',
  formulaErrors,
  productCount: (count: number) => (count === 1 ? '1 producto' : `${count} productos`),
  changesPrices: (count: number) =>
    count === 1 ? 'Cambia el precio de 1 producto.' : `Cambia el precio de ${count} productos.`,
  deleteKeepsPrices: (count: number) =>
    count === 1
      ? 'La usa 1 producto, que conserva su precio.'
      : `La usan ${count} productos, que conservan su precio.`,
  deleteTax: 'Pero deja de contar como impuesto: esa parte del precio va a figurar como ganancia.',
}
