export const review = {
  title: 'Para revisar',
  position: (place: number, count: number, hasMore: boolean) =>
    hasMore ? `Para revisar: ${place} de más de ${count}` : `Para revisar: ${place} de ${count}`,
  notice: (count: number, hasMore: boolean) => {
    if (hasMore) return `Hay más de ${count} cosas para revisar, porque varias PCs las cambiaron sin verse.`
    return count === 1
      ? 'Hay 1 cosa para revisar, porque varias PCs la cambiaron sin verse.'
      : `Hay ${count} cosas para revisar, porque varias PCs las cambiaron sin verse.`
  },
  open: 'Revisar',
  nothing: 'No hay nada para revisar.',
  later: 'Dejar para después',
  settledElsewhere: 'El anterior ya se resolvió en otra PC.',

  changed: 'Se cambió en varias PCs sin que se vieran. Elegí qué queda.',
  deletedInOne: 'Se eliminó en una PC mientras se cambiaba en otra. Elegí qué queda.',
  isSameProduct: '¿Es el mismo producto?',
  sameBarcode: (barcode: string) => `Dos PCs cargaron el código ${barcode} sin verse. Si es el mismo producto, elegí qué queda.`,
  sameName: (name: string) => `Dos PCs cargaron ${name} sin verse. Si es el mismo producto, elegí qué queda.`,
  isSameVariable: '¿Es la misma variable?',
  sameVariableName: (name: string, other: string) =>
    `Dos PCs crearon ${name} sin verse. Si son distintas, la segunda se va a llamar ${other}.`,

  chooseAll: 'Elegir todo',
  product: 'Producto',
  variable: 'Variable',
  deleteIt: 'Eliminar',
  keepIt: 'Dejar',
  photoOf: (place: number) => `Foto ${place}`,
  photoToCome: 'Todavía no llegó',
  withoutBarcode: 'Sin código',
  price: 'Precio',
  costAnd: (cost: string, formula: string) => `Costo ${cost}, ${formula}`,
  quantityHint: 'Si son las mismas unidades, elegí cuántas hay. Si cada PC cargó otras, sumalas.',
  addUnits: (count: number) => `Sumar las dos: ${count.toLocaleString('es')}`,
  chooseQuantity: 'Falta elegir cuántas hay',
  chooseValue: 'Falta elegir cuánto vale',
  isTax: 'Es un impuesto',
  isNotTax: 'No es un impuesto',

  itIsTheSame: 'Es el mismo',
  itIsTheSameVariable: 'Es la misma',
  areDistinct: 'Son distintos',
  areDistinctVariables: 'Son distintas',
  saveAndEdit: 'Guardar y editar',
}
