<script lang="ts">
  import type { LucideIcon } from '@lucide/svelte'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { focusField } from '$shared/keyboard/shortcuts'
  import Field, { boxClass } from './Field.svelte'

  type Props = {
    label: string
    /** Its place in the form. */
    digit?: PlaceDigit
    value: string
    /** What is written comes to, beside the label. */
    result?: string
    error?: string
    /** Help for writing. */
    hint?: string
    Icon?: LucideIcon
    /** The unit, before what is written. */
    prefix?: string
    /** Shows the keyboard of numbers on touch screens. */
    numeric?: boolean
    maxlength?: number
    /** What the user should know even from another field. */
    status?: string
    /** Runs with Enter, instead of accepting the form. */
    onaccept?: () => void
    /** Takes the focus when it appears. */
    focused?: boolean
    /** Runs when the user leaves the field, or accepts it, after changing it. */
    onchange?: () => void
  }

  let {
    label,
    digit,
    value = $bindable(),
    result,
    error,
    hint,
    Icon,
    prefix,
    numeric = false,
    maxlength,
    status,
    onaccept,
    focused = false,
    onchange,
  }: Props = $props()

  let input: HTMLInputElement

  export const focus = () => focusField(input)

  export const hasFocus = () => document.activeElement === input

  const isAmount = $derived(numeric && prefix === '$')

  function onkeydown(event: KeyboardEvent) {
    if (event.key === 'Enter' && onaccept) {
      event.preventDefault()
      if (!event.repeat) onaccept()
    } else if (event.key === '+' && isAmount) {
      event.preventDefault()
      if (!event.repeat) addThousands()
    }
  }

  /** Three more zeros, as in 40 for 40.000. What is selected is about to be replaced, so it stays as it is. */
  function addThousands() {
    const { selectionStart, selectionEnd } = input
    if (!/^[1-9]\d{0,6}$/.test(value) || selectionStart !== selectionEnd) return
    value += '000'
  }

  const focusIfAsked = () => {
    if (focused) focus()
  }
</script>

<Field {label} {digit} {result} {error} {status} {hint}>
  {#snippet control(props)}
    <span class={boxClass}>
      {#if Icon}<Icon size={18} class="shrink-0 text-ink-muted" aria-hidden="true" />{/if}
      {#if prefix}<span class="text-ink-muted" aria-hidden="true">{prefix}</span>{/if}
      <input
        {...props}
        bind:this={input}
        type="text"
        inputmode={numeric ? 'decimal' : undefined}
        autocomplete="off"
        {maxlength}
        data-leaves-quick={isAmount || undefined}
        bind:value
        {onkeydown}
        {onchange}
        class="w-full min-w-0 bg-transparent py-2 outline-none"
        {@attach focusIfAsked}
      />
    </span>
  {/snippet}
</Field>
