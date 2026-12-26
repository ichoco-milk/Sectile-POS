<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { Transfer } from '$contract'
  import { ApiError } from '$shared/api/client'
  import { formatTime } from '$shared/dates'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { findTransfer, getPaymentAccount } from './api'

  type Props = {
    amountCents: number
    /** What the customer transfers to. It is empty if nobody wrote it. */
    alias: string
    /** Charges with a transfer that arrived. If it cannot, it says why by itself. */
    onpaid: (transfer: Transfer) => Promise<void>
  }

  let { amountCents, alias, onpaid }: Props = $props()

  const INTERVAL_MS = 3_000
  const RETRY_MS = 10_000
  /** Somebody left it open. */
  const MAX_WAIT_MS = 10 * 60_000

  const t = $derived(i18n.t.payments.waiting)

  /** `off` is without an account, so the cashier checks. */
  let phase = $state<'starting' | 'off' | 'waiting' | 'stopped'>('starting')
  let transfers = $state.raw<Transfer[]>([])
  let error = $state.raw<unknown>()

  // Looking again for the same customer goes on from there.
  let since: string | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let isGone = false
  let endsAt = 0
  /** Those that were already used to charge by themselves. If that failed, the cashier decides. */
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- Nothing shows it.
  const tried = new Set<string>()

  async function start() {
    try {
      const { isConnected } = await getPaymentAccount()
      phase = isConnected ? 'waiting' : 'off'
    } catch {
      phase = 'off'
    }
    if (phase === 'waiting') wait()
  }

  function wait() {
    phase = 'waiting'
    endsAt = Date.now() + MAX_WAIT_MS
    void look()
  }

  async function look() {
    let pause = INTERVAL_MS
    try {
      const found = await findTransfer(amountCents, since)
      if (isGone) return
      since = found.since
      transfers = found.transfers
      error = undefined
      if (found.isSure && !tried.has(found.transfers[0].id)) {
        tried.add(found.transfers[0].id)
        await onpaid(found.transfers[0])
        if (isGone) return
      }
    } catch (cause) {
      if (isGone) return
      error = cause
      pause = RETRY_MS
      if (cause instanceof ApiError && cause.code === 'mercadopago_token') phase = 'stopped'
    }
    if (Date.now() > endsAt) phase = 'stopped'
    if (phase === 'waiting') timer = setTimeout(look, pause)
  }

  void start()
  onDestroy(() => {
    isGone = true
    clearTimeout(timer)
  })
</script>

<div class="flex flex-col gap-3">
  {#if alias}
    <p>
      <span class="text-ink-muted">{t.alias}</span>
      <span class="block text-2xl font-bold break-all select-text" data-alias>{alias}</span>
    </p>
  {/if}
  {#if phase === 'off'}
    <p class="text-ink-muted">{t.check}</p>
  {:else if phase !== 'starting'}
    <div role="status" class="flex flex-col gap-3">
      {#each transfers.slice(0, 3) as transfer (transfer.id)}
        <div class="flex items-center justify-between gap-3 rounded-md border border-line p-3">
          <span>{t.arrived(formatTime(transfer.arrivedAt))}</span>
          <Button label={t.isThis} onclick={() => onpaid(transfer)} />
        </div>
      {/each}
      {#if error}
        <p class="font-semibold text-danger">{errorText(error)}.</p>
        <p class="text-ink-muted">{t.check}</p>
      {:else if transfers.length > 0}
        <p class="text-ink-muted">{t.whose}</p>
      {:else if phase === 'waiting'}
        <p class="flex items-center gap-3 font-semibold">
          <span
            class="size-3 shrink-0 animate-pulse rounded-full bg-accent motion-reduce:animate-none"
            aria-hidden="true"
          ></span>
          {t.waiting}
        </p>
        <p class="text-sm text-ink-muted">{t.byHand}</p>
      {/if}
    </div>
    {#if phase === 'stopped'}
      <div><Button label={t.lookAgain} onclick={wait} /></div>
    {/if}
  {/if}
</div>
