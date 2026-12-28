import { Type } from '@lucide/svelte'
import { alignField, sizeField, type Definition } from './definition'
import View from './TextView.svelte'

export const text: Definition = {
  name: (t) => t.componentNames.text,
  Icon: Type,
  fields: {
    text: { kind: 'text', label: (t) => t.text, hint: (t) => t.textHint },
    weight: {
      kind: 'choice',
      label: (t) => t.weight,
      options: [
        { value: 'normal', label: (t) => t.weights.normal },
        { value: 'bold', label: (t) => t.weights.bold },
      ],
      initial: 'normal',
    },
    size: sizeField,
    align: alignField('center'),
  },
  isEmpty: ({ text }) => text.trim() === '',
  View,
}
