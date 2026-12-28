<script lang="ts">
  import { changeOf, paidOf, totalOf } from '$features/payments'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { formatMoney } from '$shared/money'
  import { sizeClasses, type ViewProps } from './definition'

  let { options, sale }: ViewProps = $props()

  const change = $derived(changeOf(sale))
  const roundingCents = $derived(totalOf(sale) - paidOf(sale))
</script>

{#snippet amount(label: string, value: string)}
  <div class="flex justify-between gap-3">
    <dt>{label}</dt>
    <dd class="shrink-0">{value}</dd>
  </div>
{/snippet}

<dl class={sizeClasses[options.size]}>
  <!-- Always, because without it the products do not add up to the total. -->
  {#if roundingCents > 0}{@render amount(i18n.t.sales.rounding, `− ${formatMoney(roundingCents)}`)}{/if}
  <div class="flex justify-between gap-3 text-[1.25em] font-bold">
    <dt>{i18n.t.sales.total}</dt>
    <dd class="shrink-0">{formatMoney(paidOf(sale))}</dd>
  </div>
  {#if options.show === 'payment'}
    {#each sale.payments as { method, amountCents, receivedCents }, line (line)}
      {@render amount(i18n.t.payments.methods[method], formatMoney(receivedCents ?? amountCents))}
    {/each}
    {#if change !== undefined}{@render amount(i18n.t.sales.change, formatMoney(change))}{/if}
  {/if}
</dl>
