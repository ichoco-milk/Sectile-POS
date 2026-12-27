const products = (count: number) => (count === 1 ? '1 producto' : `${count} productos`)

export const excel = {
  title: 'Excel',
  open: 'Exportar o importar con Excel',
  fields: {
    barcode: 'Código de barras',
    name: 'Nombre',
    cost: 'Costo de compra',
    price: 'Precio de venta',
    quantity: 'Cantidad',
  },

  export: 'Exportar',
  exportExplanation:
    'Un archivo con todos tus productos, para verlo o cambiarlo en Excel. Los precios salen como fórmulas de Excel, así que si cambiás un costo se recalculan solos. Las variables van en otra hoja.',
  exportProducts: 'Exportar productos',
  exporting: 'Preparando el archivo…',
  productsFile: (day: string) => `productos ${day}.xlsx`,
  saved: (name: string) => `Listo. Quedó en Descargas como «${name}».`,

  import: 'Importar',
  importExplanation:
    'Traé los cambios que hiciste en ese archivo, o los productos de otro Excel. Antes de guardar nada te mostramos qué cambia.',
  chooseFile: 'Elegir archivo',
  otherFile: 'Elegir otro archivo',
  reading: 'Leyendo el archivo…',

  columnsExplanation: 'Fijate que cada dato esté en su columna. Si no es la correcta, elegí otra.',
  sheet: 'Hoja',
  nowhere: 'No está',
  column: (letters: string, title: string, example: string) =>
    `${letters}: ${[title, example && `(${example})`].filter(Boolean).join(' ')}`,

  sameNames: (count: number) =>
    count === 1 ? '1 fila sin código se llama como un producto tuyo' : `${count} filas sin código se llaman como productos tuyos`,
  sameNamesUpdate: 'Son los mismos',
  sameNamesCreate: 'Son otros',
  sameNamesSkip: 'No importarlas',
  sameNamesHelp: 'Sin código de barras de los dos lados, solo vos sabés si son el mismo producto.',
  chooseSameNames: 'Elegí una opción',
  otherStock: (count: number) => `${products(count)} con otra cantidad en el Excel`,
  keepStock: 'Dejar las del POS',
  countStock: 'Usar las del Excel',
  otherStockHelp: 'Usá las del Excel solo si son de ahora. Los productos nuevos siempre entran con la cantidad del Excel.',

  /** What the import does, in a line. */
  summary: ({
    newCount,
    changedCount,
    sameCount,
    questionCount,
    problemCount,
  }: Record<'newCount' | 'changedCount' | 'sameCount' | 'questionCount' | 'problemCount', number>) => {
    const parts = [
      newCount > 0 && (newCount === 1 ? '1 nuevo' : `${newCount} nuevos`),
      changedCount > 0 && (changedCount === 1 ? '1 cambia' : `${changedCount} cambian`),
      sameCount > 0 && (sameCount === 1 ? '1 queda igual' : `${sameCount} quedan igual`),
      questionCount > 0 && (questionCount === 1 ? '1 espera tu respuesta' : `${questionCount} esperan tu respuesta`),
      problemCount > 0 && (problemCount === 1 ? '1 no se puede importar' : `${problemCount} no se pueden importar`),
    ].filter(Boolean)
    if (parts.length === 0) return 'No encontramos productos en esta hoja.'
    return newCount + changedCount + questionCount === 0 && problemCount === 0
      ? `No hay nada para importar: ${parts.join(', ')}.`
      : `Productos: ${parts.join(', ')}.`
  },
  stockExplanation: 'Si cambiaste una cantidad, se suma o se resta la diferencia, así no se pierde lo que vendiste mientras tanto.',
  changedVariables: (names: string[]) =>
    `${names.join(', ')} ${names.length === 1 ? 'tiene otro valor' : 'tienen otro valor'} en el Excel. Las variables no se importan: se usa el valor del POS.`,
  importCount: (count: number) => `Importar ${products(count)}`,
  importAll: 'Importar',
  importing: 'Guardando una copia e importando. Con miles de productos puede tardar unos segundos…',
  done: (created: number, changed: number) =>
    `Listo: ${[
      (created > 0 || changed === 0) && (created === 1 ? '1 producto nuevo' : `${created} productos nuevos`),
      changed > 0 && (changed === 1 ? '1 producto cambiado' : `${changed} productos cambiados`),
    ]
      .filter(Boolean)
      .join(' y ')}.`,
  copyKept: 'Antes de importar se guardó una copia de todos tus datos en esta PC.',
  goToInventory: 'Ir al inventario',

  row: (number: number) => `Fila ${number}`,
  empty: 'vacío',
  withoutName: 'Sin nombre',
  sections: {
    problem: (count: number) => (count === 1 ? 'No se puede importar 1 fila' : `No se pueden importar ${count} filas`),
    question: (count: number) => (count === 1 ? 'Espera tu respuesta 1 fila' : `Esperan tu respuesta ${count} filas`),
    changed: (count: number) => (count === 1 ? 'Cambia 1 producto' : `Cambian ${count} productos`),
    new: (count: number) => (count === 1 ? 'Entra 1 producto nuevo' : `Entran ${count} productos nuevos`),
  },
  andMore: (count: number) => `Y ${count} más.`,
  problems: {
    name_missing: () => 'Falta el nombre.',
    name_long: () => 'El nombre es demasiado largo.',
    name_ambiguous: () => 'Hay más de un producto con ese nombre. Ponele el código de barras.',
    barcode_damaged: (text: string) =>
      `Excel arruinó el código de barras (${text}). Poné la columna como Texto y escribilo de nuevo.`,
    barcode_taken: (text: string) => `Ese código de barras ya es de ${text}.`,
    barcode_repeated: (text: string) => `Hay más de un producto con el código ${text}.`,
    cost: (text: string) => `El costo no es un número válido: ${text}`,
    price_missing: () => 'Falta el precio de venta.',
    price: (text: string) => `El precio no es válido: ${text}`,
    formula: (reason: string) => `El precio no se entiende: ${reason}.`,
    quantity: (text: string) => `La cantidad no es un número entero: ${text}`,
    quantity_low: (text: string) => `La cantidad quedaría en ${text}.`,
    deleted: () => 'Este producto se eliminó del POS después de hacer el archivo.',
    repeated: (_text: string, row: number) => `Es el mismo que el de la fila ${row}.`,
  },
  warnings: {
    formula_lost: (formula: string) => `Pasa a tener un precio fijo. Se pierde su fórmula: ${formula}`,
    formula_unknown: (formula: string) => `El POS no puede tener la fórmula ${formula}. Queda el resultado, como precio fijo.`,
    other_price: (price: string) => `En el Excel el precio es ${price}, pero esta fórmula en el POS da otro.`,
    changed_meanwhile: () => 'También se cambió en el POS después de hacer el archivo. Queda lo del Excel.',
  },

  sales: {
    open: 'Exportar a Excel',
    title: 'Exportar ventas a Excel',
    explanation: 'Un archivo con las ventas, lo que se vendió en cada una, y las anuladas aparte.',
    first: 'Desde',
    last: 'Hasta',
    backwards: 'Es antes que el primer día',
    export: 'Exportar',
    file: (first: string, last: string) => `ventas ${first === last ? first : `${first} a ${last}`}.xlsx`,
  },
}
