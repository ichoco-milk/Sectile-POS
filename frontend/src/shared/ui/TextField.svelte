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
    focused = false,
    onchange,
  }: Props = $props()

  let input: HTMLInputElement

  export const focus = () => focusField(input)

  export const hasFocus = () => document.activeElement === input

  const focusIfAsked = () => {
    if (focused) focus()
  }
</script>

<Field {label} {digit} {result} {error} {hint}>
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
        bind:value
        {onchange}
        class="w-full min-w-0 bg-transparent py-2 outline-none"
        {@attach focusIfAsked}
      />
    </span>
  {/snippet}
</Field>
