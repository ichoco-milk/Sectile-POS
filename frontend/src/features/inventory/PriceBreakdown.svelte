<script lang="ts">
  import type { FormulaAnalysis, PriceStep } from '$contract'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'

  type Props = {
    analysis?: FormulaAnalysis
    /** Of the product, even if the price does not use it. Null or undefined if unknown. */
    costCents: number | null | undefined
  }

  let { analysis, costCents }: Props = $props()

  const t = $derived(i18n.t.inventory)
  const calculation = $derived(analysis?.calculation)

  const profitCents = $derived(
    calculation && costCents != null
      ? calculation.priceCents - (calculation.taxCents ?? 0) - costCents
      : undefined,
  )
  const profitLabel = $derived.by(() => {
    if (profitCents !== undefined && profitCents < 0) return t.loss
    return calculation?.taxCents == null ? t.profitWithTaxes : t.profit(formatMoney(calculation.taxCents))
  })

  const labelOf = ({ name, percent, baseCents }: PriceStep) =>
    [name, percent && t.percentOf(percent, formatMoney(baseCents))].filter(Boolean).join(': ') || t.extraStep

  /** What to say in place of the steps, when there are none. */
  const note = $derived.by(() => {
    if (analysis?.error?.code === 'needs_cost') return t.missingCost
    return calculation && calculation.costCents === null ? t.fixedPrice : undefined
  })
</script>

{#snippet row(label: string, amount: string)}
  <div class="flex justify-between gap-4">
    <dt class="min-w-0 wrap-anywhere">{label}</dt>
    <dd class="shrink-0">{amount}</dd>
  </div>
{/snippet}

<div class="rounded-xl bg-surface p-5 shadow-card tabular-nums">
  {#if note}
    <p class="text-ink-muted">{note}</p>
  {:else if calculation && calculation.costCents !== null}
    <p class="mb-2 text-sm text-ink-muted">{t.breakdownHint}</p>
    <dl aria-label={t.breakdown} class="flex flex-col gap-1 text-ink-muted">
      {@render row(t.costStep, formatMoney(calculation.costCents))}
      {#each calculation.steps as step, index (index)}
        {@render row(labelOf(step), `${step.cents < 0 ? '−' : '+'} ${formatMoney(Math.abs(step.cents))}`)}
      {/each}
    </dl>
  {/if}
  <p class="mt-2 flex flex-wrap items-baseline justify-between gap-x-4 border-t border-line pt-2">
    <span class="font-semibold">{t.finalPrice}</span>
    <output class="text-4xl font-bold">{calculation ? formatMoney(calculation.priceCents) : '—'}</output>
  </p>
  <!-- It keeps its line when empty, so that the button below stays in its place. -->
  <p
    class={['mt-1 flex min-h-6 justify-between gap-4 font-semibold', (profitCents ?? 0) < 0 ? 'text-danger' : 'text-accent']}
  >
    {#if profitCents !== undefined}
      <span>{profitLabel}</span>
      <span class="shrink-0">{formatMoney(Math.abs(profitCents))}</span>
    {/if}
  </p>
</div>
