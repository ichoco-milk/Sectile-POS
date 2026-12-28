<script lang="ts">
  import { formatShortMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { sizeClasses, type ViewProps } from './definition'

  let { options, sale }: ViewProps = $props()
</script>

<p class={['flex flex-wrap justify-between gap-x-3', sizeClasses[options.size]]}>
  {#if options.show !== 'date'}<span>{i18n.t.sales.sale(sale.ticket)}</span>{/if}
  {#if options.show !== 'number'}<span>{formatShortMoment(sale.soldAt)}</span>{/if}
</p>
