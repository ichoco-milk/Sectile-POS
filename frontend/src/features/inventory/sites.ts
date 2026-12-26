import carrefour from './sites/carrefour.webp'
import changomas from './sites/changomas.webp'
import dia from './sites/dia.webp'
import jumbo from './sites/jumbo.webp'
import openFoodFacts from './sites/openfoodfacts.webp'

/**
 * The icons of the sites, by the name that internal/barcodes gives them. They are part of the app, so that showing one
 * does not tell the site what the user does. A site without one shows its first letter.
 */
const icons = new Map([
  ['Carrefour', carrefour],
  ['Día', dia],
  ['ChangoMás', changomas],
  ['Jumbo', jumbo],
  ['Open Food Facts', openFoodFacts],
])

export const iconOf = (site: string) => icons.get(site)

/** The sites that tell prices, as in internal/barcodes/prices.go. The last one only knows them by barcode. */
export const STORES_BY_NAME = ['Carrefour', 'Día', 'ChangoMás', 'Jumbo']
export const STORES_BY_BARCODE = [...STORES_BY_NAME, 'Precios Claros']

const names = new RegExp(`(${[...icons.keys(), 'Precios Claros'].join('|')})`)

/** Splits a text at the names of the sites, which are the odd ones of the result. */
export const splitAtSites = (text: string) => text.split(names)
