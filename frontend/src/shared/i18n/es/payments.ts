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
  transferExplanation: 'Se cobra el total justo. El alias aparece al cobrar, para dictárselo al cliente.',
  alias: 'Alias, CBU o CVU',
  aliasHint: 'Si es de Mercado Pago, abajo podés hacer que el POS avise cuando llega la plata.',
  invalidAlias: 'Un alias tiene de 6 a 20 letras, números, puntos o guiones. Un CBU o CVU tiene 22 números',

  account: {
    title: 'Avisar cuando llega la transferencia',
    explanation:
      'Con tu cuenta de Mercado Pago, el POS ve cuándo entra la plata y cobra solo. El cliente puede transferir desde cualquier banco o billetera. El alias de arriba tiene que ser de esa misma cuenta.',
    steps: {
      create: 'Abrí Mercado Pago, entrá con la cuenta del negocio y creá una aplicación. Cualquier nombre sirve.',
      activate: 'Dentro de la aplicación, entrá a las credenciales de producción y activalas.',
      paste: 'Copiá el Access Token, que empieza con APP_USR, y pegalo acá. Ojo: la Public Key es otra.',
    },
    openPage: 'Abrir Mercado Pago',
    token: 'Access Token',
    secret:
      'Es como una contraseña de tu cuenta: no se la pases a nadie. Queda cifrado en esta PC, y no va a las copias ni a las otras PCs. Si tenés más PCs, pegalo en cada una.',
    connect: 'Conectar',
    connecting: 'Probando con Mercado Pago…',
    connected: (name: string) => (name ? `Conectado con la cuenta ${name}` : 'Conectado'),
    tryIt: 'Para probarlo, transferí $ 1 a tu alias desde otra cuenta y tocá el botón. Tiene que aparecer en la lista.',
    look: 'Ver las últimas transferencias',
    looking: 'Consultando a Mercado Pago…',
    recent: 'Últimas transferencias',
    none: 'No llegó ninguna transferencia en el último día.',
    disconnect: 'Desconectar',
    disconnectQuestion: '¿Desconectar Mercado Pago?',
    disconnectWarning:
      'Esta PC deja de ver las transferencias, y vas a tener que fijarte vos si llegaron. El Access Token sigue sirviendo hasta que lo renueves en Mercado Pago.',
  },

  /** What the dialog that charges says while the customer transfers. */
  waiting: {
    alias: 'Que transfiera a',
    check: 'Antes de cobrar, fijate vos en tu cuenta que la transferencia haya llegado.',
    waiting: 'Esperando la transferencia. Cuando llegue, se cobra sola.',
    byHand: 'Si ya la viste en tu cuenta, cobrá sin esperar.',
    arrived: (time: string) => `Entró una de este monto a las ${time}`,
    isThis: 'Es esta',
    whose: 'Mercado Pago no dice de quién es. Preguntale al cliente a qué hora la hizo, y si es la suya tocá “Es esta”.',
    lookAgain: 'Seguir esperando',
  },
}
