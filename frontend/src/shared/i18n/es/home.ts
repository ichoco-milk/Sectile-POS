export const home = {
  sell: 'Empezar a vender',
  unfinishedSale: 'Hay una venta sin cobrar',
  paymentMethods: 'Métodos de pago',
  devices: 'Equipos',
  sales: 'Ventas',
  inventory: 'Inventario',
  invoices: 'Facturación',
  variables: 'Variables',
  settings: 'Configuración',
  wrongDate: (day: string) =>
    `La fecha de esta PC está mal: dice ${day}. Corregila en Windows antes de vender, o las ventas quedan con esa fecha.`,
  databaseConnecting: 'Conectando…',
  databaseReady: 'Base de datos lista',
  recover: 'Recuperar una copia',
  startOver: 'Empezar de cero',
  startOverQuestion: '¿Empezar sin los datos que tenías?',
  startOverWarning:
    'El programa queda vacío, sin productos ni ventas. Si tenés una copia de seguridad, cancelá y elegí «Recuperar una copia».',
}
