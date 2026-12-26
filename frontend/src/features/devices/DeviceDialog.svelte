<script lang="ts">
  import { Unplug } from '@lucide/svelte'
  import type { Device } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { tick } from 'svelte'
  import { renameDevice } from './api'

  type Props = {
    /** Runs after changing its name. */
    onsaved: () => void
    /** Runs when the user asks to take it out of the network. */
    onremove: (device: Device, name: string) => void
  }

  let { onsaved, onremove }: Props = $props()

  /** The maximum of internal/devices/devices.go. */
  const MAX_LENGTH = 50

  const t = $derived(i18n.t.devices)
  const formId = $props.id()

  let dialog: Dialog
  let field: TextField
  let device = $state.raw<Device>()
  let title = $state('')
  let name = $state('')
  let submitted = $state(false)
  let error = $state.raw<unknown>()
  let saving = false

  /** Expects its name with something that tells it apart if there is another one like it. */
  export async function open(opened: Device, uniqueName: string) {
    device = opened
    title = uniqueName
    name = opened.name
    submitted = false
    error = undefined
    dialog.open()
    await tick()
    field.focus()
  }

  async function save(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (saving || !device || !name.trim()) return
    saving = true
    error = undefined
    try {
      await renameDevice(device.id, name)
    } catch (cause) {
      error = cause
      return
    } finally {
      saving = false
    }
    dialog.close()
    onsaved()
  }

  function remove() {
    dialog.close()
    if (device) onremove(device, title)
  }
</script>

<Dialog bind:this={dialog} {title}>
  <form id={formId} onsubmit={save} class="mt-4 flex flex-col gap-3">
    <TextField
      bind:this={field}
      digit="1"
      label={t.name}
      bind:value={name}
      maxlength={MAX_LENGTH}
      error={submitted && !name.trim() ? i18n.t.common.required : undefined}
    />
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  <div class="mt-4">
    <Button danger digit="2" Icon={Unplug} label={device?.isThis ? t.leave : t.remove} onclick={remove} />
  </div>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary submits={formId} label={i18n.t.common.save} />
  {/snippet}
</Dialog>
