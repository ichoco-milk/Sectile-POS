<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from './Button.svelte'

  type Props = {
    page: number
    pageCount: number
    hrefToPage: (page: number) => string
  }

  let { page, pageCount, hrefToPage }: Props = $props()

  const t = $derived(i18n.t.common)
</script>

{#if pageCount > 1}
  <nav aria-label={t.pages} class="flex items-center justify-center gap-4">
    <Button action="previousPage" label={t.previousPage} href={hrefToPage(page - 1)} disabled={page <= 1} />
    <span class="tabular-nums" aria-live="polite">{t.pagePosition(page, pageCount)}</span>
    <Button action="nextPage" label={t.nextPage} href={hrefToPage(page + 1)} disabled={page >= pageCount} />
  </nav>
{/if}
