<script lang="ts">
  import { Pencil } from '@lucide/svelte'
  import type { Device } from '$contract'
  import { formatAgo } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import DeviceCard from './DeviceCard.svelte'

  type Props = {
    device: Device
    /** Its name, with something that tells it apart if there is another one like it. */
    name: string
    /** Lets the user change it. Without it, nothing of it can be changed. */
    onopen?: () => void
  }

  let { device, name, onopen }: Props = $props()

  /** Clocks are never exactly the same. */
  const MAX_CLOCK_SECONDS = 2 * 60

  /** After this long, whoever has a PC off probably no longer uses it. */
  const FORGOTTEN_MS = 30 * 24 * 60 * 60 * 1000

  const t = $derived(i18n.t.devices)
  const { isThis, status, letter, openedAt, lastSeenAt, clockAheadSeconds, changesToReceive, changesToSend } =
    $derived(device)
  const isConnected = $derived(status === 'connected')
  const isForgotten = $derived(!isConnected && !!lastSeenAt && Date.now() - Date.parse(lastSeenAt) > FORGOTTEN_MS)
  const clockMinutes = $derived(Math.round(Math.abs(clockAheadSeconds) / 60))
  const facts = $derived([openedAt && t.openFor(formatAgo(openedAt)), letter && t.tickets(letter)].filter(Boolean))
</script>

<DeviceCard {name} info={device.info} isOn={isConnected} {onopen}>
  {#if facts.length > 0}<span class="text-sm text-ink-muted">{facts.join(' · ')}</span>{/if}
  <span class={['font-semibold', isConnected ? 'text-accent' : status !== 'closed' && 'text-danger']}>
    {isThis ? t.thisDevice : t.status[status](lastSeenAt ? formatAgo(lastSeenAt) : '')}
  </span>
  {#if isForgotten}<span class="text-sm">{t.forgotten}</span>{/if}
  {#if changesToReceive > 0}<span class="text-sm">{t.receiving(changesToReceive)}</span>{/if}
  {#if changesToSend > 0}<span class="text-sm">{t.sending(changesToSend)}</span>{/if}
  {#if Math.abs(clockAheadSeconds) > MAX_CLOCK_SECONDS}
    <span class="text-sm font-semibold text-danger">{t.clockDiffers(clockMinutes)}</span>
  {/if}
  {#snippet aside()}
    {#if onopen}
      <span class="shrink-0 text-ink-muted">
        <Pencil size={18} aria-hidden="true" />
        <span class="sr-only">{isThis ? t.editThis : t.edit}</span>
      </span>
    {/if}
  {/snippet}
</DeviceCard>
