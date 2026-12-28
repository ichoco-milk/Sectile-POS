<script lang="ts">
  import { FileSpreadsheet } from '@lucide/svelte'
  import { tick } from 'svelte'
  import type { SaleSummary, SalesResponse } from '$contract'
  import { onArrival } from '$features/devices'
  import { ExportSalesDialog } from '$features/excel'
  import { dayBefore, formatDay, formatTime } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys } from '$shared/keyboard/actions'
  import { focusSelected, moveFocus } from '$shared/keyboard/arrows'
  import { register } from '$shared/keyboard/shortcuts'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { boxClass } from '$shared/ui/Field.svelte'
  import KeyBadge from '$shared/ui/KeyBadge.svelte'
  import Pagination from '$shared/ui/Pagination.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getSales } from './api'

  /** Before any sale. While a year is being written, it is of other times. */
  const FIRST_DAY = '2020-01-01'

  const t = $derived(i18n.t.sales)

  const requestedDay = $derived(route.params.get('day') ?? '')
  const requestedPage = $derived(Number(route.params.get('page')) || 1)

  let current = $state.raw<SalesResponse>()
  let error = $state.raw<unknown>()
  let selectedId = $state<string>()
  let list: HTMLElement
  let exportDialog: ExportSalesDialog

  const relativeDay = $derived(
    current?.day === dayBefore(0) ? t.today : current?.day === dayBefore(1) ? t.yesterday : undefined,
  )
  const paidCents = $derived(current?.totals.reduce((sum, { amountCents }) => sum + amountCents, 0) ?? 0)

  // A response that arrives after a newer request is ignored.
  let lastRequest = 0

  /** Returns whether there is something new to show. */
  async function load(): Promise<boolean> {
    const request = ++lastRequest
    try {
      const response = await getSales(requestedDay, requestedPage)
      if (request !== lastRequest) return false
      current = response
      error = undefined
      return true
    } catch (cause) {
      if (request === lastRequest) error = cause
      return false
    }
  }

  async function open() {
    if (!(await load())) return
    // The one that the address names, as after seeing it, or else the first.
    const named = current?.sales.find(({ id }) => id === route.params.get('sale'))
    selectedId = (named ?? current?.sales.at(0))?.id
    await tick()
    focusSelected(list)
  }

  $effect(() => {
    void open()
  })

  onArrival(load)

  const nameOf = ({ firstItem, itemCount }: SaleSummary) =>
    itemCount > 1 ? t.andMore(firstItem, itemCount - 1) : firstItem

  const hrefToDay = (day: string) => hrefTo(paths.sales, { day })

  const hrefToPage = (page: number) => hrefTo(paths.sales, { day: current?.day ?? '', page })

  function goToDay({ currentTarget }: Event & { currentTarget: HTMLInputElement }) {
    if (currentTarget.value && currentTarget.validity.valid) location.hash = hrefToDay(currentTarget.value)
  }

  const dayShortcut = (element: HTMLElement) =>
    register({ element, keys: actionKeys.search, label: t.day, repeats: false, run: () => element.focus() })
</script>

<Screen hasOwnScroll title={t.title} backHref={hrefTo(paths.home)}>
  {#snippet search()}
    <label class={[boxClass, 'bg-canvas']}>
      <input
        type="date"
        aria-label={t.day}
        value={current?.day}
        min={FIRST_DAY}
        max={dayBefore(0)}
        onchange={goToDay}
        class="bg-transparent py-1.5 outline-none"
        {@attach dayShortcut}
      />
      <KeyBadge keys={actionKeys.search} />
    </label>
  {/snippet}
  {#snippet actions()}
    <Button
      iconOnly="right"
      Icon={FileSpreadsheet}
      action="excel"
      label={i18n.t.excel.sales.open}
      onclick={() => exportDialog.open(current?.day ?? dayBefore(0))}
    />
  {/snippet}

  {#if current}
    <div class="flex items-center justify-between gap-4">
      <Button
        action="previousDay"
        label={t.previousDay}
        href={hrefToDay(current.previousDay)}
        disabled={!current.previousDay}
      />
      <h2 class="min-w-0 text-center text-lg font-bold">
        {#if relativeDay}{relativeDay},{/if}
        <span class={[relativeDay && 'font-normal']}>{formatDay(current.day)}</span>
      </h2>
      <Button action="nextDay" label={t.nextDay} href={hrefToDay(current.nextDay)} disabled={!current.nextDay} />
    </div>
    <div class="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 tabular-nums">
      <p>
        <span class="mr-2 text-3xl font-bold">{formatMoney(paidCents)}</span>
        <span class="text-ink-muted">{t.count(current.saleCount)}</span>
      </p>
      <p class="flex flex-wrap gap-x-6">
        {#each current.totals as { method, amountCents } (method)}
          <span>{i18n.t.payments.methods[method]}: <strong>{formatMoney(amountCents)}</strong></span>
        {/each}
      </p>
    </div>
  {/if}

  <main bind:this={list} tabindex="-1" class="min-h-0 flex-1 overflow-y-auto outline-none">
    {#if error}
      <ErrorMessage {error} onretry={open} />
    {:else if !current}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else if current.sales.length === 0}
      <p class="text-ink-muted">{t.empty}</p>
    {:else}
      <ol class="flex flex-col gap-2 p-1" {@attach moveFocus('moveInList', i18n.t.keyboard.move)}>
        {#each current.sales as sale (sale.id)}
          <li>
            <a
              href={hrefTo(paths.sale, { sale: sale.id, day: current.day, page: current.page })}
              draggable="false"
              aria-current={sale.id === selectedId}
              onfocus={() => (selectedId = sale.id)}
              class={[
                'flex items-center gap-4 rounded-xl bg-surface px-4 py-2.5 shadow-card outline-none',
                sale.id === selectedId ? 'ring-4 ring-focus' : 'hover:ring-2 hover:ring-line',
              ]}
            >
              <span class="min-w-11 text-right font-semibold tabular-nums">{formatTime(sale.soldAt)}</span>
              <span class="text-ink-muted tabular-nums">{sale.ticket}</span>
              <span class="min-w-0 flex-1 truncate">{nameOf(sale)}</span>
              {#if sale.isCancelled}
                <span class="font-semibold text-danger">{t.cancelled}</span>
              {:else}
                {#if sale.lacksInvoice}<span class="text-sm font-semibold text-warning">{t.lacksInvoice}</span>{/if}
                <span class="text-ink-muted">
                  {sale.methods.map((method) => i18n.t.payments.methods[method]).join(', ')}
                </span>
              {/if}
              <span class={['min-w-24 text-right font-semibold tabular-nums', sale.isCancelled && 'line-through']}>
                {formatMoney(sale.paidCents)}
              </span>
            </a>
          </li>
        {/each}
      </ol>
    {/if}
  </main>

  {#if current}<Pagination page={current.page} pageCount={current.pageCount} {hrefToPage} />{/if}
</Screen>

<ExportSalesDialog bind:this={exportDialog} />
