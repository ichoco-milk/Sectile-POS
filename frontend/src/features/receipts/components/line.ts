import { Minus } from '@lucide/svelte'
import { type Definition } from './definition'
import View from './LineView.svelte'

export const line: Definition = {
  name: (t) => t.componentNames.line,
  Icon: Minus,
  fields: {
    style: {
      kind: 'choice',
      label: (t) => t.lineStyle,
      options: [
        { value: 'dashed', label: (t) => t.lineStyles.dashed },
        { value: 'solid', label: (t) => t.lineStyles.solid },
      ],
      initial: 'dashed',
    },
  },
  View,
}
