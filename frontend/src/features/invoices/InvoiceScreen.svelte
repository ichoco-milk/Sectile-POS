<script lang="ts">
  import { FileCheck, Printer, Trash2 } from '@lucide/svelte'
  import {
    InvoiceNeedCredit,
    InvoiceStatusAuthorized,
    InvoiceStatusDiscarded,
    InvoiceStatusPending,
    InvoiceStatusRejected,
    type Invoice,
    type InvoiceOverview,
  } from '$contract'
  import { getReceiptSettings } from '$features/receipts'
  import { newestAnswer } from '$shared/answers'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { discardInvoice, getInvoice, getOverview } from './api'
  import CreditDialog from './CreditDialog.svelte'
  import InvoicePaper from './InvoicePaper.svelte'
  import ProblemMessage from './ProblemMessage.svelte'

  // Each invoice is a new screen, so what the address says is read once.
  const id = route.params.get('invoice') ?? ''
  const isFromSale = route.params.get('from') === 'sale'
  const page = Number(route.params.get('page')) || 1

  const POLL_MS = 1500

  const t = $derived(i18n.t.invoices)

  let invoice = $state.raw<Invoice>()
  let overview = $state.raw<InvoiceOverview>()
  let error = $state.raw<unknown>()
  /** The most common one, unless the settings say another. */
  let paperWidthMm = $state(80)
  let creditDialog = $state<CreditDialog>()
  let discardDialog: ConfirmDialog

  const isPending = $derived(invoice?.status === InvoiceStatusPending)
  const title = $derived.by(() => {
    if (!invoice) return t.title
    return invoice.isCredit ? t.creditNote(invoice.letter) : t.invoice(invoice.letter)
  })
  const backHref = $derived(
    isFromSale && invoice ? hrefTo(paths.sale, { sale: invoice.saleId }) : hrefTo(paths.invoices, { page }),
  )

  const ask = newestAnswer()

  async function load() {
    const isNewest = ask()
    try {
      const loaded = await Promise.all([getInvoice(id), getOverview()])
      if (!isNewest()) return
      ;[invoice, overview] = loaded
      error = undefined
    } catch (cause) {
      if (isNewest()) error = cause
    }
  }
  void load()
  getReceiptSettings().then(
    ({ design }) => (paperWidthMm = design.paperWidthMm),
    () => {},
  )

  $effect(() => {
    if (!isPending) return
    const timer = window.setInterval(load, POLL_MS)
    return () => window.clearInterval(timer)
  })
</script>

<Screen {title} {backHref}>
  <main class="flex flex-col items-start gap-5 print:block">
    {#if error}
      <ErrorMessage {error} onretry={load} />
    {:else if !invoice}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else}
      <div role="status" class="flex max-w-2xl flex-col gap-2 empty:hidden print:hidden">
        {#if isPending}
          <p>{invoice.isHere ? t.waiting : t.waitingElsewhere(invoice.deviceName)}</p>
          {#if invoice.isHere && overview?.problem}<ProblemMessage problem={overview.problem} />{/if}
        {:else if invoice.status === InvoiceStatusRejected}
          <p class="font-semibold text-danger">{t.rejected}</p>
        {:else if invoice.status === InvoiceStatusDiscarded}
          <p>{t.discarded}</p>
        {:else if invoice.needs === InvoiceNeedCredit}
          <p class="font-semibold text-danger">{t.needsCredit}</p>
        {/if}
        {#if invoice.notes.length > 0}
          <p>{t.arcaSays}:</p>
          <ul class="flex list-disc flex-col gap-1 pl-5 select-text wrap-anywhere">
            {#each invoice.notes as note, index (index)}<li>{note}</li>{/each}
          </ul>
        {/if}
      </div>
      <div class="flex flex-wrap gap-3 empty:hidden print:hidden">
        {#if invoice.status === InvoiceStatusAuthorized}
          <Button
            primary={invoice.needs !== InvoiceNeedCredit}
            action={invoice.needs !== InvoiceNeedCredit ? 'quick' : undefined}
            digit={invoice.needs === InvoiceNeedCredit ? '5' : undefined}
            Icon={Printer}
            label={t.print}
            onclick={() => window.print()}
          />
        {/if}
        {#if invoice.needs === InvoiceNeedCredit}
          <Button primary action="quick" Icon={FileCheck} label={t.makeCredit} onclick={() => creditDialog?.open()} />
        {/if}
        {#if invoice.canDiscard}
          <Button danger Icon={Trash2} action="remove" label={t.discard} onclick={() => discardDialog.open()} />
        {/if}
        {#if !isFromSale && invoice.ticket}
          <Button digit="2" label={t.seeSale} href={hrefTo(paths.sale, { sale: invoice.saleId })} />
        {/if}
      </div>
      {#if invoice.status === InvoiceStatusAuthorized}<InvoicePaper {invoice} {paperWidthMm} />{/if}
    {/if}
  </main>
</Screen>

{#if invoice}
  <CreditDialog
    bind:this={creditDialog}
    {invoice}
    ondone={() => invoice && (location.hash = hrefTo(paths.sale, { sale: invoice.saleId }))}
  />
{/if}
<ConfirmDialog
  bind:this={discardDialog}
  question={t.discardQuestion}
  warning={t.discardWarning}
  confirmLabel={t.discard}
  action={() => discardInvoice(id)}
  onsuccess={load}
/>
