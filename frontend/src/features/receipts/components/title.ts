import { Heading } from '@lucide/svelte'
import { alignField, sizeField, type Definition } from './definition'
import View from './TitleView.svelte'

export const title: Definition = {
  name: (t) => t.componentNames.title,
  Icon: Heading,
  fields: { text: { kind: 'text', label: (t) => t.text }, size: sizeField, align: alignField('center') },
  isEmpty: ({ text }) => text.trim() === '',
  View,
}
