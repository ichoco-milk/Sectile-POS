import { ShoppingBasket } from '@lucide/svelte'
import { sizeField, type Definition } from './definition'
import View from './ItemsView.svelte'

export const items: Definition = {
  name: (t) => t.componentNames.items,
  Icon: ShoppingBasket,
  isNeeded: true,
  fields: {
    layout: {
      kind: 'choice',
      label: (t) => t.itemLayout,
      options: [
        { value: 'one_line', label: (t) => t.itemLayouts.one_line },
        { value: 'two_lines', label: (t) => t.itemLayouts.two_lines },
      ],
      initial: 'one_line',
    },
    size: sizeField,
  },
  View,
}
