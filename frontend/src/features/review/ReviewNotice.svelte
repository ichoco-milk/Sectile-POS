<script lang="ts">
  import type { ReviewResponse } from '$contract'
  import { onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import { getReview } from './api'

  const t = $derived(i18n.t.review)

  let review = $state.raw<ReviewResponse>()

  const count = $derived(review ? review.variables.length + review.products.length : 0)

  async function load() {
    // If it fails, the screen already says that there is no database.
    review = await getReview().catch(() => review)
  }

  onArrival(load)
  void load()
</script>

{#if count > 0}
  <div class="flex items-center gap-4 rounded-xl bg-surface px-4 py-3 shadow-card">
    <p class="flex-1 font-semibold">{t.notice(count, review?.hasMore ?? false)}</p>
    <Button label={t.open} href={hrefTo(paths.review)} />
  </div>
{/if}
