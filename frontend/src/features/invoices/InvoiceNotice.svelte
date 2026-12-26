<script lang="ts">
  import type { InvoiceOverview } from '$contract'
  import { formatMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import { getOverview } from './api'
  import { certificateWarning } from './certificate'

  /** ARCA takes seconds, and is down for hours now and then. */
  const LATE_MS = 60 * 60 * 1000

  const t = $derived(i18n.t.invoices)

  let overview = $state.raw<InvoiceOverview>()

  // If it fails, the screen already says that there is no database.
  getOverview().then(
    (loaded) => (overview = loaded),
    () => {},
  )

  /** What the user has to solve. What is only a test can wait. */
  const problem = $derived(overview && !overview.isTest ? problemOf(overview) : undefined)

  function problemOf({ pendingSince, toCheckCount, certificateEndsAt }: InvoiceOverview): string | undefined {
    if (toCheckCount > 0) return t.toCheckCount(toCheckCount)
    if (pendingSince && Date.now() - Date.parse(pendingSince) > LATE_MS) return t.pendingSince(formatMoment(pendingSince))
    return certificateWarning(certificateEndsAt)
  }
</script>

{#if problem}
  <div class="flex items-center gap-4 rounded-xl bg-surface px-4 py-3 shadow-card">
    <p class="flex-1 font-semibold text-danger">{problem}</p>
    <Button label={t.see} href={hrefTo(paths.invoices)} />
  </div>
{/if}
