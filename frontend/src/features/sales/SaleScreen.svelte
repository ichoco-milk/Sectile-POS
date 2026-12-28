<script lang="ts">
  import { ReceiptText, Undo2 } from '@lucide/svelte'
  import { formatMoment } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import type { Sale } from '$contract'
  import { onArrival } from '$features/devices'
  import { SaleInvoices } from '$features/invoices'
  import { changeOf, paidOf, totalOf } from '$features/payments'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { cancelSale, getSale } from './api'

  // Each sale is a new screen, so what the address says is read once.
  const id = route.params.get('sale') ?? ''
  const day = route.params.get('day') ?? ''
  const page = Number(route.params.get('page')) || 1
  // Right after charging it, it is not seen from its day.
  const backHref = day ? hrefTo(paths.sales, { day, page, sale: id }) : hrefTo(paths.sell)

  const t = $derived(i18n.t.sales)

  let sale = $state.raw<Sale>()
  let error = $state.raw<unknown>()
  let isInvoiced = $state(false)
  let cancelDialog: ConfirmDialog

  const rounding = $derived(sale ? totalOf(sale) - paidOf(sale) : 0)
  const change = $derived(sale && changeOf(sale))

  async function load() {
    try {
      sale = await getSale(id)
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()
  onArrival(load)
</script>

{#snippet row(label: string, amount: string, isMain = false)}
  <div class={['flex items-baseline justify-between gap-4', isMain ? 'text-xl font-bold' : 'text-ink-muted']}>
    <dt>{label}</dt>
    <dd class="shrink-0">{amount}</dd>
  </div>
{/snippet}

<Screen title={sale ? t.sale(sale.ticket) : t.title} {backHref}>
  <main class="flex max-w-2xl flex-col gap-5">
    {#if error}
      <ErrorMessage {error} onretry={load} />
    {:else if !sale}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else}
      <p>{formatMoment(sale.soldAt)}</p>
      {#if sale.cancelledAt}
        <p class="font-semibold text-danger">{t.cancelledAt(formatMoment(sale.cancelledAt))}</p>
      {/if}
      <section class="rounded-xl bg-surface p-5 shadow-card tabular-nums">
        <ul aria-label={t.items} class="flex flex-col gap-2 border-b border-line pb-4">
          {#each sale.items as { name, quantity, priceCents }, index (index)}
            <li class="flex gap-3">
              <span class="min-w-10 text-right font-semibold">{quantity.toLocaleString(i18n.language)} ×</span>
              <span class="min-w-0 flex-1">
                <span class="wrap-anywhere">{name}</span>
                {#if quantity > 1}
                  <span class="block text-sm text-ink-muted">{t.each(formatMoney(priceCents))}</span>
                {/if}
              </span>
              <span class="shrink-0 font-semibold">{formatMoney(quantity * priceCents)}</span>
            </li>
          {/each}
        </ul>
        <dl class="flex flex-col gap-1 pt-4">
          {#if rounding > 0}
            {@render row(t.total, formatMoney(totalOf(sale)))}
            {@render row(t.rounding, `− ${formatMoney(rounding)}`)}
          {/if}
          {#each sale.payments as { method, amountCents }, index (index)}
            {@render row(i18n.t.payments.methods[method], formatMoney(amountCents), true)}
          {/each}
          {#if change !== undefined}
            {@render row(t.paidWith, formatMoney(paidOf(sale) + change))}
            {@render row(t.change, formatMoney(change))}
          {/if}
        </dl>
        {#if sale.payments.some(({ transferId }) => transferId)}
          <p class="pt-1 text-ink-muted">{t.transferArrived}</p>
        {/if}
      </section>
      <SaleInvoices saleId={sale.id} isCancelled={sale.cancelledAt !== null} bind:isInvoiced>
        <Button
          primary
          action="quick"
          Icon={ReceiptText}
          label={i18n.t.receipts.make}
          href={hrefTo(paths.receipt, { sale: id, day, page: day && page })}
        />
      </SaleInvoices>
      {#if !sale.cancelledAt}
        <div>
          <Button danger Icon={Undo2} action="remove" label={t.cancel} onclick={() => cancelDialog.open()} />
        </div>
      {/if}
    {/if}
  </main>
</Screen>

<ConfirmDialog
  bind:this={cancelDialog}
  question={sale ? t.cancelQuestion(sale.ticket) : ''}
  warning={[sale && t.cancelWarning(formatMoney(paidOf(sale))), isInvoiced && i18n.t.invoices.cancelledSale]
    .filter(Boolean)
    .join(' ')}
  confirmLabel={t.cancelConfirm}
  action={() => cancelSale(id)}
  onsuccess={load}
/>
