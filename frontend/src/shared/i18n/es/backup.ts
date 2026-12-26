export const backup = {
  title: 'Copia de seguridad',
  explanation:
    'Si se rompe esta PC, sin una copia perdés todo. Elegí una carpeta que esté en otro lado: un pendrive, otra PC, o una que se suba sola a la nube, como las de Google Drive y OneDrive. El POS guarda ahí una copia por hora si hubo cambios, y otra al cerrarlo. Las fotos van aparte, en la carpeta pos-photos: si movés las copias a otro lado, llevala también.',
  folder: 'Carpeta',
  folderQuestion: '¿Dónde guardar las copias de seguridad?',
  choose: 'Elegir…',
  copyNow: 'Copiar ahora',
  running: 'Copiando…',
  upToDate: 'Está todo copiado.',
  pending: (count: number) => (count === 1 ? 'Hay 1 cambio sin copiar.' : `Hay ${count} cambios sin copiar.`),
  nothingToCopy: 'Todavía no hay nada para copiar.',
  lastCopy: (when: string) => `Última copia: ${when}`,
  failed: (reason: string) => `No se pudo copiar. ${reason}. Se vuelve a intentar solo cada minuto.`,
  sameDisk:
    'Esa carpeta está en el mismo disco que tus datos. Si el disco se rompe perdés las dos cosas, salvo que la carpeta se suba a la nube.',
  noFolder: 'Tus datos no tienen copia de seguridad',
  neverCopied: 'Todavía no se pudo hacer ninguna copia de seguridad',
  oldCopy: (when: string) => `La última copia de seguridad es del ${when}`,
  solve: 'Resolver',
  restoreTitle: 'Recuperar los datos de una copia',
  noCopies: 'Esa carpeta no tiene copias.',
  findCopies: 'Buscar copias',
  recoverExplanation: 'Para recuperar tus datos, elegí la carpeta donde están las copias.',
  recoverInstead:
    'También podés volver a una copia entera: elegí la carpeta donde están. Lo que hiciste después de esa copia se pierde.',
  restore: 'Recuperar',
  restoreQuestion: (when: string) => `¿Recuperar los datos del ${when}?`,
  restoreWarning:
    'Reemplaza todo lo que hay en esta PC por lo que había en ese momento. Antes se guarda una copia de lo que hay ahora, para poder volver.',
  restoreInNetwork:
    'Como esta PC comparte sus datos, lo que ya tienen las otras vuelve solo cuando se conectan. Por eso no sirve para deshacer un cambio.',
  restoring: 'Recuperando. Puede tardar unos minutos, no cierres el POS.',
  restored: 'Los datos están recuperados',
  missingPhotos:
    'No están junto a la copia, en la carpeta pos-photos. Si la tenés en otro lado, ponela ahí y volvé a recuperar la misma copia.',
  damaged: 'Una parte de los datos de esta PC está dañada',
  repairExplanation:
    'Puede pasar por un corte de luz o porque falla el disco. Reparar junta todo lo que todavía se puede leer con la última copia de seguridad. Si guardás las copias en un pendrive o en otra PC, conectalos antes.',
  repair: 'Reparar',
  repairQuestion: '¿Reparar los datos de esta PC?',
  repairWarning:
    'Puede tardar unos minutos, y mientras tanto no se puede vender en esta PC. Lo que hay ahora se guarda aparte.',
  repairing: 'Reparando. Puede tardar unos minutos, no cierres el POS.',
  repaired: 'Los datos están reparados',
  allRepaired: 'Se recuperó todo.',
  notRepaired: 'No se pudo leer nada',
  nothingRepaired:
    'El POS quedó vacío. Podés recuperar una copia acá abajo, o unir esta PC con otra que tenga los datos.',
  nothingRepairedInNetwork: 'El POS quedó vacío. Lo que tienen las otras PCs vuelve solo cuando se conectan.',
  lostChanges: (count: number) =>
    count === 1 ? 'No se pudo leer 1 cambio.' : `No se pudieron leer ${count} cambios.`,
  lostInNetwork: 'Si otra PC los tiene, vuelven solos cuando se conecta.',
  lostHere: 'Revisá si falta algo en el inventario y en las ventas.',
  lostPhotos: (count: number) => (count === 1 ? '1 producto quedó sin foto.' : `${count} productos quedaron sin foto.`),
  outOfNetwork: 'Esta PC quedó fuera de su red. Volvé a unirla desde Equipos.',
}
