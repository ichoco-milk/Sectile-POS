<script lang="ts">
  import { IssuerConditionMonotributo, type Invoice, type InvoiceItem } from '$contract'
  import { formatShortDay } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Paper from '$shared/ui/Paper.svelte'
  import { formatCuit } from './cuit'

  type Props = {
    invoice: Invoice
    /** That of the roll. */
    paperWidthMm: number
  }

  let { invoice, paperWidthMm }: Props = $props()

  const DOC_CUIT = 80
  const DOC_NONE = 99
  const FINAL_CONSUMER = 5
  /** Those who get an invoice A, but cannot use all of its IVA. */
  const SMALL_TAXPAYERS = [6, 13, 16]
  /** What a reader of QR needs around it, in modules. */
  const QR_MARGIN = 4

  const t = $derived(i18n.t.invoices)
  const p = $derived(i18n.t.invoices.paper)

  const { issuer, customer } = $derived(invoice)
  const vatCents = $derived(invoice.vat.reduce((sum, { cents }) => sum + cents, 0))
  // Only an invoice A tells the prices without their IVA.
  const isDetailed = $derived(invoice.letter === 'A')
  const itemsCents = $derived(invoice.items.reduce((sum, item) => sum + lineOf(item), 0))
  const roundingCents = $derived((isDetailed ? invoice.netCents + invoice.exemptCents : invoice.totalCents) - itemsCents)

  const qrSize = $derived((invoice.qr?.size ?? 0) + 2 * QR_MARGIN)

  const withoutVat = (cents: number, basisPoints: number) =>
    isDetailed ? Math.round((cents * 10_000) / (10_000 + Math.max(0, basisPoints))) : cents

  /** How much an item adds up to, as this invoice shows it. */
  function lineOf({ quantity, priceCents, vatBasisPoints }: InvoiceItem): number {
    return withoutVat(quantity * priceCents, vatBasisPoints)
  }

  const formatRate = (basisPoints: number) =>
    basisPoints < 0 ? p.exempt : `${(basisPoints / 100).toLocaleString(i18n.language)} %`

  /** With the minus before the sign, as the rest of the app writes it. */
  const formatDifference = (cents: number) => (cents < 0 ? `− ${formatMoney(-cents)}` : formatMoney(cents))
</script>

{#snippet field(label: string, value: string)}
  <p>{label}: <span class="inline-block">{value}</span></p>
{/snippet}

{#snippet amount(label: string, cents: number)}
  <div class="flex justify-between gap-3">
    <dt>{label}</dt>
    <dd class="shrink-0">{formatDifference(cents)}</dd>
  </div>
{/snippet}

<Paper label={t.title} widthMm={paperWidthMm} class="text-xs">
  <div class="flex flex-col gap-3">
    <header class="flex flex-col gap-0.5">
      <h2 class="text-center text-sm font-bold">{issuer.name}</h2>
      <p>{issuer.address}</p>
      {@render field(p.cuit, formatCuit(issuer.cuit))}
      {#if issuer.condition}<p>{t.configure.issuerConditions[issuer.condition]}</p>{/if}
      {@render field(p.grossIncome, issuer.grossIncome)}
      {@render field(p.startedOn, formatShortDay(issuer.startedOn))}
    </header>

    <section class="flex items-center gap-3 border-y border-current py-2">
      <p class="border border-current px-2 py-1 text-center leading-none">
        <span class="block text-2xl font-bold">{invoice.letter}</span>
        <span class="text-[0.6rem] whitespace-nowrap">{p.code(invoice.typeCode)}</span>
      </p>
      <div>
        <p class="text-sm font-bold">{invoice.isCredit ? t.creditNote(invoice.letter) : t.invoice(invoice.letter)}</p>
        <p>{p.number} {invoice.number}</p>
        {@render field(p.day, formatShortDay(invoice.day))}
        {#if invoice.credited}{@render field(p.credited, invoice.credited)}{/if}
      </div>
    </section>

    {#if invoice.isTest}<p class="border border-current p-1 text-center font-bold uppercase">{p.noValue}</p>{/if}

    <section>
      {#if customer.docType === DOC_NONE}
        <p>{p.toFinalConsumer}</p>
      {:else}
        <p class="font-bold">{customer.name}</p>
        {#if customer.docType === DOC_CUIT}
          {@render field(t.cuit, formatCuit(customer.docNumber))}
        {:else}
          {@render field(t.dni, customer.docNumber.toLocaleString(i18n.language))}
        {/if}
        <p>{t.conditions[customer.condition]}</p>
        {#if customer.address}<p>{customer.address}</p>{/if}
      {/if}
    </section>

    <ul class="flex flex-col gap-1 border-t border-current pt-2">
      {#each invoice.items as item, index (index)}
        <li>
          <p>{item.name}</p>
          <p class="flex justify-between gap-3">
            <span>
              {item.quantity.toLocaleString(i18n.language)} × {formatMoney(withoutVat(item.priceCents, item.vatBasisPoints))}
              {#if isDetailed}({formatRate(item.vatBasisPoints)}){/if}
            </span>
            <span class="shrink-0">{formatMoney(lineOf(item))}</span>
          </p>
        </li>
      {/each}
    </ul>

    <dl class="flex flex-col gap-0.5 border-t border-current pt-2">
      {#if roundingCents !== 0}{@render amount(p.rounding, roundingCents)}{/if}
      {#if isDetailed}
        {@render amount(p.net, invoice.netCents)}
        {#if invoice.exemptCents > 0}{@render amount(p.exempt, invoice.exemptCents)}{/if}
        {#each invoice.vat as { basisPoints, cents } (basisPoints)}
          {@render amount(p.vat(formatRate(basisPoints)), cents)}
        {/each}
      {/if}
      <div class="flex justify-between gap-3 text-base font-bold">
        <dt>{p.total}</dt>
        <dd class="shrink-0">{formatMoney(invoice.totalCents)}</dd>
      </div>
    </dl>

    {#if invoice.letter === 'B' && issuer.condition !== IssuerConditionMonotributo && customer.condition === FINAL_CONSUMER}
      <section>
        <p class="font-bold">{p.transparency}</p>
        <dl>{@render amount(p.containedVat, vatCents)}</dl>
      </section>
    {:else if isDetailed && SMALL_TAXPAYERS.includes(customer.condition)}
      <p>{p.creditLegend}</p>
    {/if}

    <footer class="flex flex-col items-center gap-1 border-t border-current pt-2 text-center">
      {#if invoice.qr}
        <svg
          role="img"
          aria-label={p.qr}
          class="w-[40mm]"
          viewBox="{-QR_MARGIN} {-QR_MARGIN} {qrSize} {qrSize}"
          shape-rendering="crispEdges"
        >
          <path d={invoice.qr.path} fill="currentColor" />
        </svg>
      {/if}
      {#if !invoice.isTest}<p class="font-bold">{p.authorized}</p>{/if}
      {@render field(p.cae, invoice.cae)}
      {@render field(p.caeDue, formatShortDay(invoice.caeDue))}
    </footer>
  </div>
</Paper>
