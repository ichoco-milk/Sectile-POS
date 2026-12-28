import { Info } from '@lucide/svelte'
import { alignField, sizeField, type Definition } from './definition'
import View from './NoticeView.svelte'

export const notice: Definition = {
  name: (t) => t.componentNames.notice,
  Icon: Info,
  isNeeded: true,
  fields: {
    text: {
      kind: 'text',
      label: (t) => t.text,
      initial: (t) => t.notInvoice,
      hint: (t) => t.noticeHint,
      missing: (t) => t.noticeMissing,
    },
    size: sizeField,
    align: alignField('center'),
  },
  View,
}
