<script lang="ts">
  import { FileCheck } from '@lucide/svelte'
  import {
    InvoiceNeedCredit,
    InvoiceStatusAuthorized,
    InvoiceStatusPending,
    type InvoiceOverview,
    type InvoiceSummary,
  } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { getOverview, getSaleInvoices } from './api'
  import CreditDialog from './CreditDialog.svelte'
  import CustomerDialog from './CustomerDialog.svelte'
  import InvoiceRow from './InvoiceRow.svelte'

  type Props = {
    saleId: string
    isCancelled: boolean
    /** Whether cancelling the sale leaves an invoice to undo. */
    isInvoiced?: boolean
  }

  let { saleId, isCancelled, isInvoiced = $bindable(false) }: Props = $props()

  const POLL_MS = 1500

  const t = $derived(i18n.t.invoices)

  let overview = $state.raw<InvoiceOverview>()
  let invoices = $state.raw<InvoiceSummary[]>([])
  let customerDialog: CustomerDialog
  let creditDialog = $state<CreditDialog>()

  /** Those of the environment in which this PC invoices now. */
  const current = $derived(invoices.filter(({ isTest }) => isTest === overview?.isTest))
  const isWaiting = $derived(current.some(({ status }) => status === InvoiceStatusPending))
  const hasInvoice = $derived(
    current.some(
      ({ isCredit, status }) => !isCredit && (status === InvoiceStatusPending || status === InvoiceStatusAuthorized),
    ),
  )
  const toCredit = $derived(current.find(({ needs }) => needs === InvoiceNeedCredit))
  const canInvoice = $derived(overview?.isReady && !isCancelled && !hasInvoice)

  $effect(() => {
    isInvoiced = current.some(({ isCredit, status }) => !isCredit && status === InvoiceStatusAuthorized)
  })

  /** If it fails, the sale is still there, and says what happens. */
  async function load() {
    const loaded = await Promise.all([getOverview(), getSaleInvoices(saleId)]).catch(() => undefined)
    if (loaded) [overview, invoices] = loaded
  }

  // Cancelling the sale changes what is left to do.
  $effect(() => {
    void isCancelled
    void load()
  })

  $effect(() => {
    if (!isWaiting) return
    const timer = window.setInterval(load, POLL_MS)
    return () => window.clearInterval(timer)
  })

  // Right after charging it, the button there already said what for.
  let wasOpened = false
  $effect(() => {
    if (!canInvoice || wasOpened || !route.params.has('invoice')) return
    wasOpened = true
    void customerDialog.open()
  })
</script>

{#if invoices.length > 0 || canInvoice}
  <section class="flex flex-col gap-3" aria-label={t.title} {@attach moveFocus('moveInList', i18n.t.keyboard.move)}>
    {#each invoices as invoice (invoice.id)}
      <InvoiceRow {invoice} from="sale" />
    {/each}
    <div class="flex gap-3">
      {#if canInvoice}
        <Button
          primary
          action="quick"
          Icon={FileCheck}
          label={invoices.length > 0 ? t.makeAgain : t.make}
          onclick={() => customerDialog.open()}
        />
      {/if}
      {#if toCredit}
        <Button primary action="quick" Icon={FileCheck} label={t.makeCredit} onclick={() => creditDialog?.open()} />
      {/if}
    </div>
  </section>
{/if}

<CustomerDialog bind:this={customerDialog} {saleId} ondone={load} />
{#if toCredit}<CreditDialog bind:this={creditDialog} invoice={toCredit} ondone={load} />{/if}
