<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { cancelPairing } from './api'
  import { network } from './network.svelte'

  const t = $derived(i18n.t.devices)
  const request = $derived(network.current?.pairingRequest)

  let notice = $state<HTMLElement>()

  // What opened last is above the rest, so it has to open again after each dialog.
  $effect(() => {
    const shown = notice
    if (!shown) return
    shown.showPopover()
    function stayAbove({ target, newState }: ToggleEvent) {
      if (!(target instanceof HTMLDialogElement) || newState !== 'open') return
      shown?.hidePopover()
      shown?.showPopover()
    }
    document.addEventListener('toggle', stayAbove, true)
    return () => document.removeEventListener('toggle', stayAbove, true)
  })

  async function cancel() {
    // If it fails, the code expires on its own.
    await cancelPairing().catch(() => {})
    await network.refresh()
  }
</script>

<!-- It never takes the focus and has no keys, because whoever is selling may be scanning. The PC that shows
     it does not accept anything: the code goes in the other one. A dialog may be open, so it is a popover, which goes
     above. Then its button works once the dialog is closed. -->
{#if request}
  <div
    bind:this={notice}
    popover="manual"
    role="alert"
    class="fixed inset-x-0 top-auto bottom-6 mx-auto flex w-fit max-w-[calc(100%-3rem)] items-center gap-6 rounded-xl border-2 border-primary bg-surface px-6 py-4 text-ink shadow-lg"
  >
    <div>
      <p class="font-semibold wrap-anywhere">{t.requestTitle(request.deviceName)}</p>
      <p class="text-ink-muted">{request.isMerging ? t.mergingHelp(request.deviceName) : t.requestHelp}</p>
    </div>
    {#if !request.isMerging}
      <output class="text-4xl font-bold whitespace-nowrap tabular-nums">
        {request.code.slice(0, 3)}
        {request.code.slice(3)}
      </output>
    {/if}
    <Button label={i18n.t.common.cancel} onclick={cancel} />
  </div>
{/if}
