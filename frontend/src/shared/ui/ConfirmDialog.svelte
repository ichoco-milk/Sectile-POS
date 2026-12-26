<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from './Button.svelte'
  import Dialog from './Dialog.svelte'
  import ErrorMessage from './ErrorMessage.svelte'

  type Props = {
    question: string
    warning: string
    confirmLabel: string
    /** Whether something is lost. */
    danger?: boolean
    /** What it says instead of the warning while the action runs, if that takes a while. */
    progress?: string
    /** Runs on confirmation. If it fails, the dialog stays open and shows the error. */
    action: () => Promise<void>
    onsuccess: () => void
    /** Runs however the dialog was closed. */
    onclose?: () => void
  }

  let { question, warning, confirmLabel, danger = true, progress, action, onsuccess, onclose }: Props = $props()

  let dialog: Dialog
  let running = $state(false)
  let error = $state<unknown>()

  const isBusy = $derived(running && progress !== undefined)

  export function open() {
    error = undefined
    dialog.open()
  }

  async function confirm() {
    // Disabling the button instead would take the focus from it, and Enter with it.
    if (running) return
    running = true
    error = undefined
    try {
      await action()
    } catch (cause) {
      error = cause
      return
    } finally {
      running = false
    }
    dialog.close()
    onsuccess()
  }
</script>

<Dialog bind:this={dialog} title={question} {isBusy} {onclose}>
  <p class="text-ink-muted">{isBusy ? progress : warning}</p>
  {#if error}
    <div class="mt-3"><ErrorMessage {error} /></div>
  {/if}
  {#snippet actions()}
    <Button action="back" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button {danger} primary={!danger} isDefault label={confirmLabel} onclick={confirm} />
  {/snippet}
</Dialog>
