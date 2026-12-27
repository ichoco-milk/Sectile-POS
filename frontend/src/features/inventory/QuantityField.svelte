<script lang="ts">
  import { Boxes } from '@lucide/svelte'
  import { untrack } from 'svelte'
  import { QuantityChangeKindCount, QuantityChangeKindMove, type QuantityChange } from '$contract'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { calculateQuantity, saysHowMany, writeQuantity } from './quantity'

  type Props = {
    /** How many units there were. */
    initial: number
    /** What the user did with them, null if nothing. Undefined while it is not a quantity. */
    value: QuantityChange | null | undefined
    digit?: PlaceDigit
    /** Shows what is wrong even if the user has not left the field yet. */
    showsError: boolean
  }

  let { initial, value = $bindable(), digit, showsError }: Props = $props()

  const t = $derived(i18n.t.inventory)

  let field: TextField

  export const focus = () => field.focus()

  // What an operation such as +1 starts from: the last quantity that was left in the field.
  let current = $state(untrack(() => initial))
  let text = $state(untrack(() => writeQuantity(initial)))
  let wasLeft = $state(false)
  // Once the user has said how many there are, what they add or take out corrects that count.
  let counted = $state(false)

  // Adding some to a stock below 0 may not be enough to reach it.
  const lowest = $derived(counted ? 0 : Math.min(0, initial))
  const result = $derived(calculateQuantity(text, current, lowest))
  const error = $derived(
    typeof result === 'string' && (showsError || wasLeft) ? t.quantityErrors[result] : undefined,
  )
  // A plain number already says how many there are.
  const shownResult = $derived(
    typeof result === 'number' && text.trim() !== writeQuantity(result) ? writeQuantity(result) : undefined,
  )

  function write(written: string) {
    text = written
    wasLeft = false
    const quantity = calculateQuantity(written, current, lowest)
    value = typeof quantity === 'number' ? changeTo(quantity, counted || saysHowMany(written, current)) : undefined
  }

  /** From how many there were, however many steps it took. */
  function changeTo(quantity: number, isCount: boolean): QuantityChange | null {
    if (quantity === initial) return null
    return isCount
      ? { kind: QuantityChangeKindCount, amount: quantity }
      : { kind: QuantityChangeKindMove, amount: quantity - initial }
  }

  /** Leaves the result in place of the operations, so that they are not applied twice. */
  function settle() {
    wasLeft = true
    // Read once: result changes as soon as current does.
    const quantity = result
    if (typeof quantity === 'string') return
    counted ||= saysHowMany(text, current)
    current = quantity
    text = writeQuantity(quantity)
  }
</script>

<TextField
  bind:this={field}
  label={t.quantity}
  {digit}
  Icon={Boxes}
  result={shownResult}
  hint={initial < 0 ? t.oversoldHint : t.quantityHint}
  {error}
  numeric
  bind:value={() => text, write}
  onchange={settle}
/>
