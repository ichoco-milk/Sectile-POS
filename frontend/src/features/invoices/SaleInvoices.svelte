<script lang="ts">
  import { FileCheck } from '@lucide/svelte'
  import type { Snippet } from 'svelte'
  import {
    InvoiceNeedCredit,
    InvoiceStatusAuthorized,
    InvoiceStatusPending,
    type InvoiceOverview,
    type InvoiceSummary,
  } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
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
    /** What else can be done with the sale, before its invoice. */
    children: Snippet
  }

  let { saleId, isCancelled, isInvoiced = $bindable(false), children }: Props = $props()

  const POLL_MS = 1500

  const t = $derived(i18n.t.invoices)

  let overview = $state.raw<InvoiceOverview>()
  let invoices = $state.raw<InvoiceSummary[]>([])
  let customerDialog: CustomerDialog
  let creditDialog = $state<CreditDialog>()

  /** Those of the environment in which this PC invoices now. */
  const current = $derived(invoices.filter(({ isTest }) => isTest === overview?.isTest))
  const isWaiting = $derived(current.some(({ status }) => status === InvoiceStatusPending))
  const live = $derived(
    current.find(
      ({ isCredit, status }) => !isCredit && (status === InvoiceStatusPending || status === InvoiceStatusAuthorized),
    ),
  )
  const toCredit = $derived(current.find(({ needs }) => needs === InvoiceNeedCredit))
  const canInvoice = $derived(overview?.isReady && !isCancelled && !live)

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

<section class="flex flex-col gap-3" {@attach moveFocus('moveInList', i18n.t.keyboard.move)}>
  <div class="flex flex-wrap gap-3">
    {@render children()}
    {#if canInvoice}
      <Button
        digit="5"
        Icon={FileCheck}
        label={invoices.length > 0 ? t.makeAgain : t.make}
        onclick={() => customerDialog.open()}
      />
    {:else if live}
      <Button digit="5" Icon={FileCheck} label={t.seeInvoice} href={hrefTo(paths.invoice, { invoice: live.id, from: 'sale' })} />
    {/if}
    {#if toCredit}
      <Button digit="7" Icon={FileCheck} label={t.makeCredit} onclick={() => creditDialog?.open()} />
    {/if}
  </div>
  {#each invoices as invoice (invoice.id)}
    <InvoiceRow {invoice} from="sale" />
  {/each}
</section>

<CustomerDialog bind:this={customerDialog} {saleId} ondone={load} />
{#if toCredit}<CreditDialog bind:this={creditDialog} invoice={toCredit} ondone={load} />{/if}
