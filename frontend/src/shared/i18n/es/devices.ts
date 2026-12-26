const plural = (count: number, one: string, many: string) => (count === 1 ? one : `${count.toLocaleString('es')} ${many}`)

export const devices = {
  title: 'Equipos',
  alone:
    'Esta PC trabaja sola. Si la unís con otras, todas comparten los productos, el stock y las ventas, y cada una puede seguir vendiendo aunque las demás estén apagadas.',
  allShared: 'Todo lo de esta PC ya está copiado en otra.',
  unshared: (count: number) =>
    count === 1
      ? 'Hay 1 cambio que todavía no está en otra PC. Se copia solo cuando otra se conecta.'
      : `Hay ${count.toLocaleString('es')} cambios que todavía no están en otra PC. Se copian solos cuando otra se conecta.`,
  removed:
    'Otra PC quitó a esta de la red. Tiene todos los datos hasta ese momento y podés seguir vendiendo, pero ya no los comparte. Si fue un error, escaneá y volvé a unirlas.',
  removedShort: 'Fuera de la red',
  removedUnshared: (count: number) =>
    count === 1
      ? 'Hay 1 cambio que las otras no tienen. Para copiarlo, volvé a unirlas.'
      : `Hay ${count.toLocaleString('es')} cambios que las otras no tienen. Para copiarlos, volvé a unirlas.`,
  /** Accepts being out of the network. */
  stayAlone: 'Seguir sola',
  unknownChanges: 'Llegaron cambios de una versión más nueva del POS. Actualizalo en esta PC para verlos.',
  notFindable:
    'Otro programa de esta PC usa el lugar del POS en la red, así que las demás no la van a encontrar. Buscalas desde acá.',

  thisDevice: 'Esta PC',
  /** One that is no longer in the network. */
  unknownDevice: 'Otra PC',
  openFor: (ago: string) => `POS abierto ${ago}`,
  tickets: (letter: string) => `Tickets ${letter}-`,
  status: {
    connected: () => 'Conectada',
    closed: (ago: string) => `Tiene el POS cerrado. Vista ${ago}`,
    silent: (ago: string) => (ago ? `No responde. Vista ${ago}` : 'Todavía no se conectó'),
    unlinked: () => 'Ya no reconoce a esta PC. Escaneá y volvé a unirlas.',
    older: () => 'Tiene una versión vieja del POS. Actualizala para que se conecten.',
    newer: () => 'Tiene una versión más nueva del POS. Actualizá el de esta PC para que se conecten.',
  },
  receiving: (count: number) => `Recibiendo ${plural(count, '1 cambio', 'cambios')}…`,
  sending: (count: number) => `Enviando ${plural(count, '1 cambio', 'cambios')}…`,
  clockDiffers: (minutes: number) =>
    `Su hora difiere en ${plural(minutes, '1 minuto', 'minutos')} de la de esta PC. Corregí la que esté mal.`,

  forgotten: 'Hace más de un mes que no se conecta. Si ya no la usás, quitala de la red.',

  edit: 'Cambiar nombre o quitar',
  editThis: 'Cambiar nombre o salir de la red',
  name: 'Nombre',
  remove: 'Quitar de la red',
  removeQuestion: (name: string) => `¿Quitar ${name} de la red?`,
  removeWarning: 'Deja de compartir datos con las demás y pasa a trabajar sola. Lo que ya tiene copiado sigue en su disco.',
  removeMissing: 'Ahora no está conectada: lo que haya vendido sin copiar no va a llegar, salvo que la vuelvas a unir.',
  leave: 'Salir de la red',
  leaveQuestion: '¿Sacar esta PC de la red?',
  leaveWarning: 'Se queda con todos los datos y pasa a trabajar sola. Para que vuelva, hay que unirla otra vez con un código.',
  leaveUnshared: (count: number) =>
    count === 1
      ? 'Hay 1 cambio que todavía no está en otra PC, y no va a llegar salvo que la vuelvas a unir.'
      : `Hay ${count.toLocaleString('es')} cambios que todavía no están en otra PC, y no van a llegar salvo que la vuelvas a unir.`,

  scan: 'Escanear',
  found: 'Equipos encontrados',
  scanning: 'Buscando PCs que tengan el POS abierto…',
  link: 'Unir',
  otherNetwork: 'Ya está en otra red. Para unirlas, una de las dos tiene que salir de la suya.',
  incompatible: 'Tiene otra versión del POS. Actualizá las dos',

  helpTitle: '¿No aparece?',
  help: 'Abrí el POS en esa PC y entrá en Equipos. Las dos tienen que estar en la misma red: el wifi de invitados suele separarlas.',
  firewall: 'Windows puede estar bloqueando la conexión con otras PCs. Permitila en las dos.',
  openFirewall: 'Permitir en Windows',
  address: 'Buscarla por su IP',
  find: 'Buscar',

  linkTitle: (name: string) => `Unir con ${name}`,
  askingForCode: 'Pidiendo un código…',
  codeHelp: (name: string) => `${name} muestra un código de 6 números. Escribilo acá.`,
  code: 'Código',
  codeLength: 'Son 6 números',
  anotherCode: 'Pedir otro código',

  requestTitle: (name: string) => `${name} quiere unirse con esta PC`,
  requestHelp: 'Escribí este código en esa PC.',
  mergingHelp: (name: string) => `Las dos tienen datos. Seguí en ${name}, y no apagues ninguna.`,

  /** What the home says of the network. */
  connectedCount: (connected: number, total: number) => `${connected} de ${total} conectadas`,
  unsharedCount: (count: number) => `${plural(count, '1 cambio', 'cambios')} sin copiar en otra PC`,

  /** What happens with those that do not get what is being done. */
  missing: {
    delete: (names: string, count: number) =>
      count === 1
        ? `${names} no está conectada, y lo va a seguir viendo hasta que se conecte.`
        : `${names} no están conectadas, y lo van a seguir viendo hasta que se conecten.`,
    count: (names: string, count: number) =>
      count === 1
        ? `${names} no está conectada. Si vendió de este producto, contalo otra vez cuando se conecte.`
        : `${names} no están conectadas. Si vendieron de este producto, contalo otra vez cuando se conecten.`,
    variable: (names: string, count: number) =>
      count === 1
        ? `${names} no está conectada, y sigue con el valor de antes hasta que se conecte.`
        : `${names} no están conectadas, y siguen con el valor de antes hasta que se conecten.`,
    remove: (names: string, count: number) =>
      count === 1
        ? `${names} no está conectada, y puede seguir compartiendo con ella hasta que se conecte.`
        : `${names} no están conectadas, y pueden seguir compartiendo con ella hasta que se conecten.`,
  },
}
