<script lang="ts">
  import { CircleCheckBig, FileCheck, ReceiptText } from '@lucide/svelte'
  import type { Sale } from '$contract'
  import { getOverview } from '$features/invoices'
  import { changeOf, paidOf } from '$features/payments'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'

  let { sale }: { sale: Sale } = $props()

  const t = $derived(i18n.t.sales)
  const change = $derived(changeOf(sale))

  // Who does not invoice with the app sees nothing about it.
  let canInvoice = $state(false)
  getOverview().then(
    ({ isReady }) => (canInvoice = isReady),
    () => {},
  )
</script>

<div role="status" class="flex flex-col items-center gap-3 text-center">
  <CircleCheckBig size={48} class="text-accent" aria-hidden="true" />
  <p class="text-lg font-semibold">{t.charged(sale.ticket)}</p>
  {#if change === undefined}
    <p class="text-4xl font-bold tabular-nums">{formatMoney(paidOf(sale))}</p>
    <p class="text-ink-muted">{sale.payments.map(({ method }) => i18n.t.payments.methods[method]).join(', ')}</p>
    {#if sale.payments.some(({ transferId }) => transferId)}
      <p class="font-semibold text-accent">{t.transferArrived}</p>
    {/if}
  {:else}
    <p class="text-ink-muted">{t.change}</p>
    <p class="text-6xl font-bold text-accent tabular-nums">{formatMoney(change)}</p>
  {/if}
</div>
<div class="mt-6 flex flex-wrap justify-center gap-3">
  <Button
    action="quick"
    Icon={ReceiptText}
    label={i18n.t.receipts.make}
    href={hrefTo(paths.receipt, { sale: sale.id, from: 'sell' })}
  />
  {#if canInvoice}
    <Button
      digit="5"
      Icon={FileCheck}
      label={i18n.t.invoices.make}
      href={hrefTo(paths.sale, { sale: sale.id, invoice: 1 })}
    />
  {/if}
  <Button digit="6" label={t.seeSale} href={hrefTo(paths.sale, { sale: sale.id })} />
</div>
