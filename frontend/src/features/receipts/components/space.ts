import { MoveVertical } from '@lucide/svelte'
import { sizeField, type Definition } from './definition'
import View from './SpaceView.svelte'

export const space: Definition = {
  name: (t) => t.componentNames.space,
  Icon: MoveVertical,
  fields: { size: sizeField },
  View,
}
