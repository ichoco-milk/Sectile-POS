import { Image } from '@lucide/svelte'
import { alignField, sizeField, type Definition } from './definition'
import View from './ImageView.svelte'

export const image: Definition = {
  name: (t) => t.componentNames.image,
  Icon: Image,
  fields: { image: { kind: 'image', label: (t) => t.image }, size: sizeField, align: alignField('center') },
  isEmpty: ({ image }, images) => !images[image],
  View,
}
