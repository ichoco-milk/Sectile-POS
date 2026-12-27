<script lang="ts">
  import { Send, Settings } from '@lucide/svelte'
  import type { InvoiceOverview, InvoicesResponse, InvoiceSummary } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'
  import { poll } from '$shared/poll'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Pagination from '$shared/ui/Pagination.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getInvoices, getOverview, sendInvoices } from './api'
  import { certificateWarning } from './certificate'
  import InvoiceHelp from './InvoiceHelp.svelte'
  import InvoiceRow from './InvoiceRow.svelte'
  import ProblemMessage from './ProblemMessage.svelte'

  const POLL_MS = 3000

  const t = $derived(i18n.t.invoices)
  const requestedPage = $derived(Number(route.params.get('page')) || 1)

  let overview = $state.raw<InvoiceOverview>()
  let invoices = $state.raw<InvoicesResponse>()
  let error = $state.raw<unknown>()

  const warning = $derived(certificateWarning(overview?.certificateEndsAt ?? null))

  async function load() {
    const page = requestedPage
    try {
      const loaded = await Promise.all([getOverview(), getInvoices(page)])
      if (page !== requestedPage) return
      ;[overview, invoices] = loaded
      error = undefined
    } catch (cause) {
      error = cause
    }
  }

  // Those that are pending get authorized while the user looks.
  $effect(() => {
    void requestedPage
    return poll(load, POLL_MS)
  })

  async function send() {
    try {
      await sendInvoices()
      await load()
    } catch (cause) {
      error = cause
    }
  }
</script>

{#snippet list(items: InvoiceSummary[], label: string)}
  <section class="flex flex-col gap-2">
    <h2 class="text-lg font-bold">{label}</h2>
    <ol class="flex flex-col gap-2 p-1">
      {#each items as invoice (invoice.id)}
        <li><InvoiceRow {invoice} page={invoices?.page} /></li>
      {/each}
    </ol>
  </section>
{/snippet}

<Screen title={t.title} backHref={hrefTo(paths.home)}>
  {#snippet actions()}
    <InvoiceHelp />
    <Button
      iconOnly="right"
      Icon={Settings}
      action={overview && !overview.isReady ? undefined : 'quick'}
      label={t.settings} href={hrefTo(paths.invoiceSettings)}
    />
  {/snippet}

  {#if overview && !overview.isReady}
    <section class="flex max-w-3xl flex-wrap items-center gap-4 rounded-xl bg-surface p-5 shadow-card">
      <p class="min-w-60 flex-1">{t.notReady}</p>
      <Button primary action="quick" label={t.prepare} href={hrefTo(paths.invoiceSettings)} />
    </section>
  {:else if overview?.isTest}
    <p class="text-ink-muted">{t.testMode}</p>
  {/if}
  {#if warning}<p class="font-semibold text-danger">{warning}</p>{/if}

  {#if overview && overview.pendingCount > 0}
    <section role="status" class="flex flex-wrap items-center gap-4 rounded-xl bg-surface p-5 shadow-card">
      <div class="min-w-60 flex-1">
        <p>{t.pendingCount(overview.pendingCount)}</p>
        {#if overview.problem}<ProblemMessage problem={overview.problem} />{/if}
      </div>
      <Button Icon={Send} action="refresh" label={t.sendNow} onclick={send} />
    </section>
  {/if}

  <main class="flex flex-col gap-5" {@attach moveFocus('moveInList', i18n.t.keyboard.move)}>
    {#if error}<ErrorMessage {error} onretry={load} />{/if}
    {#if invoices}
      {#if invoices.toCheck.length > 0}{@render list(invoices.toCheck, t.toCheck)}{/if}
      {#if invoices.invoices.length > 0}
        {@render list(invoices.invoices, t.all)}
      {:else}
        <p class="text-ink-muted">{t.empty}</p>
      {/if}
    {:else if !error}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {/if}
  </main>

  {#if invoices}
    <Pagination page={invoices.page} pageCount={invoices.pageCount} hrefToPage={(page) => hrefTo(paths.invoices, { page })} />
  {/if}
</Screen>
