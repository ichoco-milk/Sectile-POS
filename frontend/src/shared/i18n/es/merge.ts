/** One text or the other, with the number at the start. */
const count = (number: number, one: string, many: string) => `${number.toLocaleString('es')} ${number === 1 ? one : many}`

export const merge = {
  title: (name: string) => `Unir con ${name}`,
  titleWithoutName: 'Unir las dos PCs',
  comparing: 'Comparando los productos de las dos PCs… Si tienen muchas ventas, puede tardar un minuto.',
  variables: (variables: number) =>
    `Antes de los productos hay ${count(variables, 'variable', 'variables')} para resolver, porque los precios dependen de eso.`,

  intro: 'Al unirlas, las dos van a tener todo. Antes, cada una guarda una copia de sus datos como están ahora.',
  same: (products: number) => count(products, 'producto es igual en las dos', 'productos son iguales en las dos'),
  different: (products: number) =>
    count(products, 'producto está en las dos, con algo distinto', 'productos están en las dos, con algo distinto'),
  doubtful: (products: number) =>
    count(
      products,
      'producto tiene el mismo código en las dos y otro nombre. Puede no ser el mismo, así que lo revisás después',
      'productos tienen el mismo código en las dos y otro nombre. Pueden no ser los mismos, así que los revisás después',
    ),
  onlyThere: (products: number, name: string) =>
    count(products, `producto está solo en ${name}`, `productos están solo en ${name}`),
  onlyHere: (products: number) => count(products, 'producto está solo en esta PC', 'productos están solo en esta PC'),
  nothing: 'Ninguna de las dos tiene productos.',

  details: '¿Qué queda en los que tienen algo distinto?',
  reviewLater: 'Revisarlos uno por uno',
  detailsHere: 'Lo de esta PC',
  detailsThere: (name: string) => `Lo de ${name}`,
  units: '¿Cuántas unidades hay de los que están en las dos?',
  unitsHelp: 'Si cada PC cargó otras unidades, sumalas. Si son las mismas, elegí la PC que las tiene bien contadas.',
  add: 'Sumar las de las dos',
  unitsHere: 'Las de esta PC',
  unitsThere: (name: string) => `Las de ${name}`,
  chooseUnits: 'Falta elegir cuántas unidades hay',

  link: 'Unir',
  linking: 'Uniendo las dos PCs… No apagues ninguna.',
  done: (name: string) => `Listo. Esta PC y ${name} ya comparten sus datos.`,
  toReview: (things: number) =>
    `${things === 1 ? 'Queda' : 'Quedan'} ${count(things, 'cosa', 'cosas')} para revisar, porque cada PC dice algo distinto.`,
  review: 'Revisar ahora',
  goToDevices: 'Ir a Equipos',
}
