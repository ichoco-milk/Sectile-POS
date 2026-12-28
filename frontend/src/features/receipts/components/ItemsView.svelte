<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { formatMoney } from '$shared/money'
  import { sizeClasses, type ViewProps } from './definition'

  let { options, sale }: ViewProps = $props()
</script>

<ul class={['flex flex-col gap-1', sizeClasses[options.size]]}>
  {#each sale.items as { name, quantity, priceCents }, line (line)}
    <li>
      {#if options.layout === 'two_lines'}
        <p>{name}</p>
        <p class="flex justify-between gap-3">
          <span>{quantity.toLocaleString(i18n.language)} x {formatMoney(priceCents)}</span>
          <span class="shrink-0">{formatMoney(quantity * priceCents)}</span>
        </p>
      {:else}
        <p class="flex items-end justify-between gap-3">
          <span
            >{quantity.toLocaleString(i18n.language)}x {name}:
            <span class="whitespace-nowrap">{i18n.t.sales.each(formatMoney(priceCents))}</span></span
          >
          {#if quantity > 1}<span class="shrink-0">{formatMoney(quantity * priceCents)}</span>{/if}
        </p>
      {/if}
    </li>
  {/each}
</ul>
