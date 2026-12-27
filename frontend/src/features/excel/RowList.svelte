<script lang="ts">
  import type { ExcelPreview, ExcelProduct, ExcelRowKind } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { formatMoney } from '$shared/money'
  import { problemText, warningText } from './texts'

  let { preview }: { preview: ExcelPreview } = $props()

  const t = $derived(i18n.t.excel)

  const sections = $derived(
    (
      [
        { kind: 'problem', count: preview.problemCount },
        { kind: 'question', count: preview.questionCount },
        { kind: 'changed', count: preview.changedCount },
        { kind: 'new', count: preview.newCount },
      ] satisfies { kind: ExcelRowKind; count: number }[]
    )
      .filter(({ count }) => count > 0)
      .map((section) => ({ ...section, rows: preview.rows.filter(({ kind }) => kind === section.kind) })),
  )

  const money = (cents: number | null) => (cents === null ? t.empty : formatMoney(cents))

  /** A fixed price already says all that its formula does. */
  const priceOf = ({ formula, priceCents }: ExcelProduct) =>
    /[%\p{L}]/u.test(formula) ? `${money(priceCents)} (${formula})` : money(priceCents)

  const details = (product: ExcelProduct) => [
    { label: t.fields.name, value: product.name },
    { label: t.fields.barcode, value: product.barcode || t.empty },
    { label: t.fields.cost, value: money(product.costCents) },
    { label: t.fields.price, value: priceOf(product) },
    { label: t.fields.quantity, value: String(product.quantity) },
  ]

  /** What is different, or everything but the name for a new product. */
  function changesOf(before: ExcelProduct | null, after: ExcelProduct) {
    const was = before && details(before)
    return details(after)
      .map((detail, index) => ({ ...detail, before: was?.[index].value }))
      .filter(({ value, before }, index) => (was ? value !== before : index > 0 && value !== t.empty))
  }
</script>

{#each sections as { kind, count, rows } (kind)}
  <section class="flex flex-col gap-2">
    <h3 class="font-bold">{t.sections[kind](count)}</h3>
    <ul class="flex flex-col divide-y divide-line rounded-xl bg-surface px-4 shadow-card">
      {#each rows as { number, before, after, problem, warnings } (number)}
        <li class="flex gap-4 py-2.5">
          <span class="w-16 shrink-0 text-sm leading-6 text-ink-muted tabular-nums">{t.row(number)}</span>
          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <p class="font-semibold wrap-anywhere">{before?.name || after.name || t.withoutName}</p>
            {#if problem}
              <p class="text-danger">{problemText(problem)}</p>
            {:else if kind !== 'question'}
              <dl class="flex flex-wrap gap-x-5 text-sm tabular-nums">
                {#each changesOf(before, after) as change (change.label)}
                  <div class="flex flex-wrap gap-x-1.5">
                    <dt class="text-ink-muted">{change.label}:</dt>
                    <dd class="wrap-anywhere">
                      {#if change.before !== undefined}
                        <del class="text-ink-muted">{change.before}</del>
                        <span aria-hidden="true">→</span>
                      {/if}
                      <strong>{change.value}</strong>
                    </dd>
                  </div>
                {/each}
              </dl>
            {/if}
            {#each warnings as warning (warning.code)}
              <p class="text-sm text-warning">{warningText(warning)}</p>
            {/each}
          </div>
        </li>
      {/each}
    </ul>
    {#if count > rows.length}<p class="text-ink-muted">{t.andMore(count - rows.length)}</p>{/if}
  </section>
{/each}
