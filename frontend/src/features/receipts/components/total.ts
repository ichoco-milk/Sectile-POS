import { CircleDollarSign } from '@lucide/svelte'
import { sizeField, type Definition } from './definition'
import View from './TotalView.svelte'

export const total: Definition = {
  name: (t) => t.componentNames.total,
  Icon: CircleDollarSign,
  isNeeded: true,
  fields: {
    show: {
      kind: 'choice',
      label: (t) => t.show,
      options: [
        { value: 'payment', label: (t) => t.totalParts.payment },
        { value: 'total', label: (t) => t.totalParts.total },
      ],
      initial: 'payment',
    },
    size: sizeField,
  },
  View,
}
