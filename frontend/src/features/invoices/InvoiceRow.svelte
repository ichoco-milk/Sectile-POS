<script lang="ts">
  import { InvoiceNeedCredit, InvoiceNeedNothing, InvoiceStatusAuthorized, InvoiceStatusPending, type InvoiceSummary } from '$contract'
  import { formatMoment } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'

  type Props = {
    invoice: InvoiceSummary
    /** Where Volver goes from the invoice, if it is not to the list of all. */
    from?: 'sale'
    /** The page of the list that it is in. */
    page?: number
  }

  let { invoice, from, page }: Props = $props()

  const t = $derived(i18n.t.invoices)
  const name = $derived(invoice.isCredit ? t.creditNote(invoice.letter) : t.invoice(invoice.letter))
  const details = $derived(
    [formatMoment(invoice.requestedAt), from !== 'sale' && invoice.ticket && t.ofSale(invoice.ticket), invoice.receiver]
      .filter(Boolean)
      .join(', '),
  )
  const status = $derived.by(() => {
    if (invoice.needs === InvoiceNeedNothing) return t.statuses[invoice.status]
    return invoice.needs === InvoiceNeedCredit ? t.lacksCredit : t.needsRetry
  })
  const isFine = $derived(
    invoice.needs === InvoiceNeedNothing &&
      (invoice.status === InvoiceStatusAuthorized || invoice.status === InvoiceStatusPending),
  )
</script>

<a
  href={hrefTo(paths.invoice, { invoice: invoice.id, from: from ?? '', page: page ?? '' })}
  draggable="false"
  class="flex items-center gap-4 rounded-xl bg-surface px-4 py-2.5 shadow-card outline-none hover:ring-2 hover:ring-line focus:ring-4 focus:ring-focus"
>
  <span class="min-w-0 flex-1">
    <span class="block font-semibold">
      {name} <span class="whitespace-nowrap tabular-nums">{invoice.number}</span>
      {#if invoice.isTest}<span class="ml-1 rounded bg-canvas px-1.5 text-sm font-normal text-ink-muted">{t.test}</span>{/if}
    </span>
    <span class="block truncate text-sm text-ink-muted">{details}</span>
  </span>
  <span class={['text-right', isFine ? 'text-ink-muted' : 'font-semibold text-danger']}>{status}</span>
  <span class="min-w-24 text-right font-semibold tabular-nums">{formatMoney(invoice.totalCents)}</span>
</a>
