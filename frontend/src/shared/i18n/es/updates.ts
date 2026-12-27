export const updates = {
  available: (version: string) => `Hay una versión nueva: ${version}`,
  installHelp: 'Se instala en un momento y tus datos quedan como están.',
  /** The portable version cannot replace itself. */
  downloadHelp: 'Esta es la versión portable. Bajá la nueva de GitHub.',
  seeChanges: 'Ver cambios',
  update: 'Actualizar ahora',
  later: 'Más tarde',
  question: (version: string) => `¿Actualizar a la versión ${version}?`,
  warning: 'Windows te va a pedir permiso. El POS se cierra, se actualiza y se vuelve a abrir solo.',
  progress: 'Descargando… Cuando Windows te pida permiso, elegí Sí.',
}
