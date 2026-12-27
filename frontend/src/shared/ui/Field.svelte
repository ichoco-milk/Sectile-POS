<script lang="ts" module>
  import { tick } from 'svelte'
  import type { Attachment } from 'svelte/attachments'

  /** The look of a text box, for the fields that have one. */
  export const boxClass =
    'flex items-center gap-2 rounded-md border border-field bg-surface px-3 focus-within:focus-ring has-aria-invalid:border-danger'

  /** What the control of a field needs, so that its label and its error belong to it. */
  export type ControlProps = {
    id: string
    'aria-invalid': true | undefined
    'aria-describedby': string | undefined
    [attachment: symbol]: Attachment<HTMLInputElement>
  }

  /** Takes the user to the first field with an error or, if it is a choice, to its first option. */
  export async function focusFirstError(form: HTMLFormElement) {
    await tick()
    const field = form.querySelector<HTMLElement>('[aria-invalid]')
    const target = field?.querySelector('input') ?? field
    target?.focus()
  }
</script>

<script lang="ts">
  import type { Snippet } from 'svelte'
  import { createAttachmentKey } from 'svelte/attachments'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { focusShortcut } from '$shared/keyboard/shortcuts'
  import KeyBadge from './KeyBadge.svelte'

  type Props = {
    label: string
    /** Its place in the form, which takes the focus to it. */
    digit?: PlaceDigit
    /** What is written comes to, beside the label. */
    result?: string
    error?: string
    /** What happened with what was written. */
    status?: string | Snippet
    /**
     * Help for writing, shown only while the focus is here. It keeps its room, and the
     * others take its place, so that nothing below moves.
     */
    hint?: string
    control: Snippet<[ControlProps]>
  }

  let { label, digit, result, error, status, hint, control }: Props = $props()

  const id = $props.id()
  const errorId = `${id}-error`
  const shortcut = $derived(digit && { [createAttachmentKey()]: focusShortcut(digit, label) })
</script>

<div class="group/field flex min-w-0 flex-col gap-1">
  <div class="flex gap-1.5">
    <label for={id} class="flex shrink-0 items-center gap-2 font-semibold">
      {#if digit}<KeyBadge keys={[digit]} />{/if}
      {label}
    </label>
    {#if result}<output for={id} class="min-w-0 truncate text-ink-muted">= {result}</output>{/if}
  </div>
  {@render control({
    id,
    'aria-invalid': error ? true : undefined,
    'aria-describedby': error ? errorId : undefined,
    ...shortcut,
  })}
  {#if error}
    <p id={errorId} class="text-sm font-semibold text-danger">{error}</p>
  {:else if status}
    <p class="text-sm text-ink-muted">{#if typeof status === 'string'}{status}{:else}{@render status()}{/if}</p>
  {:else if hint}
    <p class="invisible text-sm text-ink-muted group-focus-within/field:visible">{hint}</p>
  {/if}
</div>
