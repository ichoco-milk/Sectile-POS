<script lang="ts">
  import { onMount } from 'svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { holdRoute } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ProgressBar from './ProgressBar.svelte'

  type Props = {
    title: string
    explanation: string
    /** Without it, it has to end. */
    oncancel?: () => void
  }

  let { title, explanation, oncancel }: Props = $props()

  let dialog: Dialog

  // While it is on the screen, nothing else can be used nor opened.
  onMount(() => {
    const before = document.activeElement
    dialog.open()
    const release = holdRoute()
    return () => {
      release()
      // After it is gone, unless something else took the focus.
      queueMicrotask(() => {
        if (document.activeElement === document.body && before instanceof HTMLElement) before.focus()
      })
    }
  })
</script>

<Dialog bind:this={dialog} {title} isBusy={!oncancel} onclose={oncancel}>
  <p class="text-ink-muted">{explanation}</p>
  {#if oncancel}<div class="mt-6"><ProgressBar label={title} /></div>{/if}
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
  {/snippet}
</Dialog>
