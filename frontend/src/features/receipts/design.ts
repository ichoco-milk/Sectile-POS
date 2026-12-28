import { ReceiptSizeMedium, ReceiptSizeSmall, type ReceiptComponent, type ReceiptDesign } from '$contract'
import { i18n } from '$shared/i18n/i18n.svelte'
import { componentTypes, definitionOf, type ComponentType } from './components'
import { readOptions } from './components/definition'

export type PresetName = 'simple' | 'logo' | 'compact'

/** The limits of internal/receipts. */
export const MAX_COMPONENTS = 60
export const MAX_IMAGES = 5

export const newComponent = (type: ComponentType, options: ReceiptComponent['options'] = {}): ReceiptComponent => ({
  id: crypto.randomUUID(),
  type,
  options,
})

export const isNeeded = ({ type }: ReceiptComponent) => definitionOf(type)?.isNeeded ?? false

/** The paper is that of the printer, and the rest is what every shop writes. No preset loses them. */
type Own = { paperWidthMm: number; name: unknown; image: unknown; notice: ReceiptComponent['options'] }

const presets: Record<PresetName, (own: Own) => ReceiptDesign> = {
  simple: ({ paperWidthMm, name, notice }) => ({
    paperWidthMm,
    textSize: ReceiptSizeMedium,
    components: [
      newComponent('title', { text: name }),
      newComponent('sale'),
      newComponent('line'),
      newComponent('text', { text: i18n.t.receipts.items, weight: 'bold', align: 'left' }),
      newComponent('items'),
      newComponent('line'),
      newComponent('total'),
      newComponent('line'),
      newComponent('notice', notice),
    ],
  }),
  logo: ({ paperWidthMm, name, image, notice }) => ({
    paperWidthMm,
    textSize: ReceiptSizeMedium,
    components: [
      newComponent('image', { image, size: 'large' }),
      newComponent('title', { text: name }),
      newComponent('sale'),
      newComponent('line', { style: 'solid' }),
      newComponent('items', { layout: 'two_lines' }),
      newComponent('line', { style: 'solid' }),
      newComponent('total'),
      newComponent('line', { style: 'solid' }),
      newComponent('text', { text: i18n.t.receipts.thanks }),
      newComponent('notice', notice),
    ],
  }),
  // It says the same in less paper.
  compact: ({ paperWidthMm, name, notice }) => ({
    paperWidthMm,
    textSize: ReceiptSizeSmall,
    components: [
      newComponent('title', { text: name, align: 'left' }),
      newComponent('sale'),
      newComponent('items'),
      newComponent('total'),
      newComponent('notice', notice),
    ],
  }),
}

/** The one that there is until somebody changes it. */
export const originalDesign = () => presets.simple({ paperWidthMm: 80, name: '', image: '', notice: {} })

/** Starts again from a preset, with what is of the shop. The logo may be one that the design no longer shows. */
export function applyPreset(name: PresetName, design: ReceiptDesign, images: Record<string, string>): ReceiptDesign {
  const optionsOf = (type: ComponentType) => design.components.find((component) => component.type === type)?.options ?? {}
  return presets[name]({
    paperWidthMm: design.paperWidthMm,
    name: optionsOf('title').text ?? '',
    image: optionsOf('image').image || (Object.keys(images)[0] ?? ''),
    notice: 'text' in optionsOf('notice') ? { text: optionsOf('notice').text } : {},
  })
}

/** Whether another preset would lose something, because this is not one as it comes. */
export function hasOwnWork(design: ReceiptDesign, images: Record<string, string>): boolean {
  // What nobody changed is the same as what somebody left as it was.
  const valuesOf = (type: string, options: ReceiptComponent['options']) => {
    const definition = definitionOf(type)
    return definition ? readOptions(definition, options, i18n.t.receipts) : options
  }
  const contentOf = ({ textSize, components }: ReceiptDesign) =>
    JSON.stringify([textSize, components.map(({ type, options }) => [type, valuesOf(type, options)])])
  const content = contentOf(design)
  return (Object.keys(presets) as PresetName[]).every((name) => contentOf(applyPreset(name, design, images)) !== content)
}

/**
 * Makes sure that a design has what every receipt needs, whatever the version that saved it. The components of a type that this
 * version does not know stay, and are not shown.
 */
export function readDesign(saved: ReceiptDesign | null): ReceiptDesign {
  if (!saved) return originalDesign()
  const lacking = componentTypes.filter(
    (type) => definitionOf(type)?.isNeeded && !saved.components.some((component) => component.type === type),
  )
  return {
    ...saved,
    // Go says null for a component without options.
    components: [...saved.components, ...lacking.map((type) => newComponent(type))].map((component) => ({
      ...component,
      options: component.options ?? {},
    })),
  }
}

/** The IDs of the images that a design shows. */
export const imageIdsOf = ({ components }: ReceiptDesign): string[] =>
  components.map(({ options }) => options.image).filter((id): id is string => typeof id === 'string' && id !== '')

/** Whether the name of the shop is still to be written. */
export const lacksName = ({ components }: ReceiptDesign) =>
  components.some(({ type, options }) => type === 'title' && !options.text)
