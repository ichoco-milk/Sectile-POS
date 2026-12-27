<script lang="ts">
  import { Radar } from '@lucide/svelte'
  import type { NearbyDevice, NearbyResponse } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'
  import { poll } from '$shared/poll'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getNearby, removeDevice } from './api'
  import DeviceDialog from './DeviceDialog.svelte'
  import { shortCode } from './format'
  import FirewallNotice from './FirewallNotice.svelte'
  import FoundDevice from './FoundDevice.svelte'
  import LinkDialog from './LinkDialog.svelte'
  import { network } from './network.svelte'
  import NetworkDevice from './NetworkDevice.svelte'
  import RemoveDialog from './RemoveDialog.svelte'
  import ScanHelp from './ScanHelp.svelte'

  const NEARBY_POLL_MS = 1500

  const t = $derived(i18n.t.devices)

  /** Whether the user is looking for one that does not appear on its own. */
  let isScanning = $state(false)
  let nearby = $state.raw<NearbyResponse>()
  let error = $state.raw<unknown>()
  let stayAloneError = $state.raw<unknown>()

  let linkDialog: LinkDialog
  let deviceDialog: DeviceDialog
  let removeDialog: RemoveDialog

  const devices = $derived(network.current?.devices ?? [])
  const isJoined = $derived(network.current?.isJoined ?? false)
  // Those of the network are already above, unless they have to be linked again.
  const found = $derived(
    (nearby?.devices ?? []).filter(({ id }) => {
      const known = devices.find((device) => device.id === id)
      return !known || known.status === 'unlinked'
    }),
  )

  async function look() {
    try {
      nearby = await getNearby()
      error = undefined
    } catch (cause) {
      error = cause
    }
  }

  // Also before scanning: that is how both find each other when only one of the two users is looking.
  $effect(() => poll(look, NEARBY_POLL_MS))

  function onlinked() {
    isScanning = false
    void network.refresh()
  }

  /** Forgets the network that this PC was taken out of. */
  async function stayAlone() {
    const own = devices.find(({ isThis }) => isThis)
    if (!own) return
    try {
      await removeDevice(own.id)
      stayAloneError = undefined
    } catch (cause) {
      stayAloneError = cause
    }
    await network.refresh()
  }

  /** The user may have given it another one when it was in the network. */
  function nameOfFound({ id, info }: NearbyDevice) {
    return network.current?.formerDevices.find((former) => former.id === id)?.name ?? info.name
  }

  /** Two PCs can have the same name, above all if they were bought together. */
  function nameOf(id: string, name: string) {
    const others = [...devices, ...found.map((device) => ({ id: device.id, name: nameOfFound(device) }))]
    const isRepeated = others.some((other) => other.id !== id && other.name === name)
    return isRepeated ? `${name} (${shortCode(id)})` : name
  }

  const listClass = 'grid gap-3 md:grid-cols-2'
</script>

<Screen isForm title={t.title} backHref={hrefTo(paths.home)}>
  <main class="flex flex-col gap-6" {@attach moveFocus('move', i18n.t.keyboard.move)}>
    <section class="flex flex-col gap-3">
      {#if network.current}
        {const { wasRemoved, unsharedChanges } = $derived(network.current)}
        {#if wasRemoved}
          <p class="max-w-3xl font-semibold text-danger" role="status">{t.removed}</p>
          {#if unsharedChanges > 0}<p class="max-w-3xl">{t.removedUnshared(unsharedChanges)}</p>{/if}
          {#if stayAloneError}<ErrorMessage error={stayAloneError} />{/if}
          <div><Button label={t.stayAlone} onclick={stayAlone} /></div>
        {:else}
          <p class="max-w-3xl text-ink-muted" role="status">
            {#if !isJoined}
              {t.alone}
            {:else if unsharedChanges > 0}
              {t.unshared(unsharedChanges)}
            {:else}
              {t.allShared}
            {/if}
          </p>
        {/if}
        {#if network.current.unknownChanges > 0}
          <p class="max-w-3xl font-semibold text-danger">{t.unknownChanges}</p>
        {/if}
        {#if !network.current.isFindable}
          <p class="max-w-3xl font-semibold text-danger">{t.notFindable}</p>
        {/if}
      {:else}
        <p class="text-ink-muted">{i18n.t.common.loading}</p>
      {/if}
      <ul class={listClass}>
        {#each devices as device (device.id)}
          {const name = $derived(nameOf(device.id, device.name))}
          <li>
            <NetworkDevice {device} {name} onopen={isJoined ? () => deviceDialog.open(device, name) : undefined} />
          </li>
        {/each}
      </ul>
    </section>

    {#if nearby && !nearby.isFirewallOpen}<FirewallNotice />{/if}

    {#if isScanning || found.length > 0}
      <section class="flex flex-col gap-3">
        <h2 class="text-lg font-bold">{t.found}</h2>
        {#if isScanning && error}<ErrorMessage {error} />{/if}
        {#if found.length > 0}
          <ul class={listClass}>
            {#each found as device (device.id)}
              {const name = $derived(nameOf(device.id, nameOfFound(device)))}
              <li><FoundDevice {device} {name} {isJoined} onlink={() => linkDialog.open(device.id, name)} /></li>
            {/each}
          </ul>
        {/if}
        {#if isScanning}
          <p role="status" class="text-ink-muted">{t.scanning}</p>
          <ScanHelp onfound={look} />
        {/if}
      </section>
    {/if}
    {#if !isScanning}
      <div><Button primary action="add" Icon={Radar} label={t.scan} onclick={() => (isScanning = true)} /></div>
    {/if}
  </main>
</Screen>

<LinkDialog bind:this={linkDialog} {onlinked} />
<DeviceDialog
  bind:this={deviceDialog}
  onsaved={network.refresh}
  onremove={(device, name) => removeDialog.open(device, name)}
/>
<RemoveDialog bind:this={removeDialog} onremoved={network.refresh} />
