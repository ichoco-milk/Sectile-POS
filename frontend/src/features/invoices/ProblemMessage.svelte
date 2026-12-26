<script lang="ts">
  import type { InvoiceProblem } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'

  let { problem }: { problem: InvoiceProblem } = $props()
</script>

<p class="font-semibold text-danger">{i18n.t.errors[problem.code]}</p>
{#if problem.detail}
  <p class="text-sm text-ink-muted select-text wrap-anywhere">{i18n.t.invoices.arcaSays}: {problem.detail}</p>
{/if}
