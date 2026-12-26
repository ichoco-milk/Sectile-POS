<script lang="ts">
  import type { Device } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { removeDevice } from './api'
  import { network } from './network.svelte'

  /** Runs once the PC is out of the network. */
  let { onremoved }: { onremoved: () => void } = $props()

  const t = $derived(i18n.t.devices)

  let dialog: ConfirmDialog
  let device = $state.raw<Device>()
  let name = $state('')

  /** Expects its name with something that tells it apart if there is another one like it. */
  export function open(toRemove: Device, uniqueName: string) {
    device = toRemove
    name = uniqueName
    dialog.open()
  }

  const warning = $derived.by(() => {
    if (!device) return ''
    if (device.isThis) {
      const unshared = network.current?.unsharedChanges ?? 0
      return unshared > 0 ? `${t.leaveWarning} ${t.leaveUnshared(unshared)}` : t.leaveWarning
    }
    const warnings = [t.removeWarning]
    if (device.status !== 'connected') warnings.push(t.removeMissing)
    const others = network.missingBesides(device.id)
    if (others) warnings.push(t.missing.remove(others.names, others.count))
    return warnings.join(' ')
  })
</script>

<ConfirmDialog
  bind:this={dialog}
  question={device?.isThis ? t.leaveQuestion : t.removeQuestion(name)}
  {warning}
  confirmLabel={device?.isThis ? t.leave : t.remove}
  action={async () => {
    if (device) await removeDevice(device.id)
  }}
  onsuccess={onremoved}
/>
