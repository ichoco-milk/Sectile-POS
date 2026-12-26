<script lang="ts">
  import type { Snippet } from 'svelte'

  type Props = {
    title: string
    children: Snippet
    /** The buttons. The one marked isDefault gets the focus, or else the first. */
    actions: Snippet
    /** While something takes a while. Until then it has no buttons and cannot be closed. */
    isBusy?: boolean
    /** Runs however it was closed. */
    onclose?: () => void
  }

  let { title, children, actions, isBusy = false, onclose }: Props = $props()

  const id = $props.id()
  let dialog: HTMLDialogElement

  const focusDefault = () => dialog.querySelector<HTMLElement>('[data-default]')?.focus()

  export function open() {
    dialog.showModal()
    focusDefault()
  }

  export const close = () => dialog.close()

  // The buttons are back if what was running failed.
  $effect(() => {
    if (!isBusy && dialog.open) focusDefault()
  })
</script>

<dialog
  bind:this={dialog}
  {onclose}
  closedby={isBusy ? 'none' : 'closerequest'}
  aria-labelledby={id}
  class="m-auto w-full max-w-md rounded-xl bg-surface p-6 shadow-card text-ink backdrop:bg-black/50"
>
  <h2 {id} class="mb-2 text-xl font-bold wrap-anywhere">{title}</h2>
  {@render children()}
  {#if isBusy}
    <div role="progressbar" aria-labelledby={id} class="mt-6 h-1.5 overflow-hidden rounded-full bg-line">
      <div class="h-full w-1/3 animate-slide rounded-full bg-accent"></div>
    </div>
  {:else}
    <div class="mt-6 flex justify-end gap-2">{@render actions()}</div>
  {/if}
</dialog>
