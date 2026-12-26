import type { PaymentMethod } from '$contract'

const methods: Record<PaymentMethod, string> = {
  cash: 'Efectivo',
  transfer: 'Transferencia',
}

export const payments = {
  title: 'Métodos de pago',
  methods,
  cashExplanation:
    'Si no hay monedas para dar el vuelto justo, el total se redondea para abajo. La diferencia siempre es a favor del cliente, como pide la ley.',
  rounding: 'Redondear a',
  noRounding: 'Sin redondeo',
  roundingExample: (total: string, charged: string) => `Un total de ${total} se cobra ${charged}.`,
  transferExplanation:
    'Se cobra el total justo. El POS todavía no ve tu cuenta: quien cobra tiene que fijarse que la transferencia haya llegado.',
}
