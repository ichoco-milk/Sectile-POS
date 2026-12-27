<script lang="ts">
  import { ApiError } from '$shared/api/client'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { tick } from 'svelte'
  import { cancelPairing, enterPairingCode, startPairing } from './api'
  import { network } from './network.svelte'

  /** Runs once both PCs share their data. */
  let { onlinked }: { onlinked: () => void } = $props()

  const t = $derived(i18n.t.devices)
  const formId = $props.id()

  let dialog: Dialog
  let field = $state<TextField>()
  let id = $state('')
  let name = $state('')
  /** The answers of the requests before it no longer matter. */
  let lastRequest = 0
  let step = $state<'asking' | 'writing' | 'failed'>('asking')
  let code = $state('')
  /** What is wrong with the code, which can be written again. */
  let codeError = $state<string>()
  let error = $state.raw<unknown>()
  let linking = false
  /** What comes next is in another screen. */
  let isMerging = false
  /** Whether the other PC asked too, and this one is the one that shows the code (PairingNotice.svelte). */
  let isCodeHere = false
  /** Whether what is known of the network is from after the dialog was opened. */
  let isUpToDate = $state(false)

  const digits = $derived(code.replace(/\D/g, ''))

  // The other PC may ask when this one was already waiting for its code, which is no longer good then.
  $effect(() => {
    if (isUpToDate && network.current?.pairingRequest?.deviceId === id) yieldToOther()
  })

  function yieldToOther() {
    isCodeHere = true
    dialog.close()
  }

  export function open(deviceId: string, deviceName: string) {
    id = deviceId
    name = deviceName
    isMerging = false
    isCodeHere = false
    isUpToDate = false
    dialog.open()
    void ask()
  }

  async function ask() {
    const request = ++lastRequest
    step = 'asking'
    code = ''
    codeError = undefined
    try {
      await startPairing(id)
    } catch (cause) {
      if (request !== lastRequest) return
      if (!(cause instanceof ApiError && cause.code === 'code_is_here')) return fail(cause)
      await network.refresh()
      if (request === lastRequest) yieldToOther()
      return
    }
    await network.refresh()
    if (request !== lastRequest) return
    isUpToDate = true
    step = 'writing'
    await tick()
    field?.focus()
  }

  function fail(cause: unknown) {
    step = 'failed'
    error = cause
  }

  async function link(event: SubmitEvent) {
    event.preventDefault()
    if (linking) return
    codeError = digits.length === 6 ? undefined : t.codeLength
    if (codeError) return
    linking = true
    try {
      isMerging = !(await enterPairingCode(digits))
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.code === 'code_wrong')) return fail(cause)
      codeError = errorText(cause)
      field?.focus()
      return
    } finally {
      linking = false
    }
    dialog.close()
    if (isMerging) location.hash = hrefTo(paths.merge)
    else onlinked()
  }

  function onclose() {
    lastRequest++
    isUpToDate = false
    // It does nothing once they are linked. If it fails, the code expires on its own.
    if (!isMerging && !isCodeHere) void cancelPairing().catch(() => {})
  }
</script>

<Dialog bind:this={dialog} title={t.linkTitle(name)} {onclose}>
  {#if step === 'asking'}
    <p role="status" class="text-ink-muted">{t.askingForCode}</p>
  {:else if step === 'failed'}
    <ErrorMessage {error} />
  {:else}
    <p class="text-ink-muted">{t.codeHelp(name)}</p>
    <form id={formId} onsubmit={link} class="mt-4">
      <!-- Some people leave a space in the middle. -->
      <TextField bind:this={field} label={t.code} numeric maxlength={7} bind:value={code} error={codeError} />
    </form>
  {/if}
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    {#if step === 'failed'}
      <Button primary isDefault label={t.anotherCode} onclick={ask} />
    {:else}
      <Button primary submits={formId} label={t.link} disabled={step === 'asking'} />
    {/if}
  {/snippet}
</Dialog>
