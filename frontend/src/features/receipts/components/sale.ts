import { CalendarClock } from '@lucide/svelte'
import { sizeField, type Definition } from './definition'
import View from './SaleView.svelte'

export const sale: Definition = {
  name: (t) => t.componentNames.sale,
  Icon: CalendarClock,
  fields: {
    show: {
      kind: 'choice',
      label: (t) => t.show,
      options: [
        { value: 'both', label: (t) => t.saleParts.both },
        { value: 'number', label: (t) => t.saleParts.number },
        { value: 'date', label: (t) => t.saleParts.date },
      ],
      initial: 'both',
    },
    size: sizeField,
  },
  View,
}
