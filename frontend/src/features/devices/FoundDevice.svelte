<script lang="ts">
  import type { NearbyDevice } from '$contract'
  import { formatAgo } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { primaryButtonClass } from '$shared/ui/buttonClass'
  import DeviceCard from './DeviceCard.svelte'

  type Props = {
    device: NearbyDevice
    /** Its name, with something that tells it apart if there is another one like it. */
    name: string
    /** Whether this PC is already in a network, which cannot be joined with another one. */
    isJoined: boolean
    onlink: () => void
  }

  let { device, name, isJoined, onlink }: Props = $props()

  const t = $derived(i18n.t.devices)

  /** Why they cannot be linked. */
  const problem = $derived.by(() => {
    if (!device.isCompatible) return t.incompatible
    return isJoined && device.network === 'other' ? t.otherNetwork : undefined
  })
</script>

<DeviceCard {name} info={device.info} isOn onopen={onlink} disabled={problem !== undefined}>
  <span class="text-sm text-ink-muted">{t.openFor(formatAgo(device.openedAt))}</span>
  {#if problem}<span class="font-semibold">{problem}</span>{/if}
  {#snippet aside()}
    <!-- The whole card is the button. -->
    {#if !problem}<span class={[primaryButtonClass, 'shrink-0']}>{t.link}</span>{/if}
  {/snippet}
</DeviceCard>
