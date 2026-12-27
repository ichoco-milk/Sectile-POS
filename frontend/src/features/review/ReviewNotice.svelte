<script lang="ts">
  import type { ReviewResponse } from '$contract'
  import { onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Notice from '$shared/ui/Notice.svelte'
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
  <Notice text={t.notice(count, review?.hasMore ?? false)} label={t.open} href={hrefTo(paths.review)} tone="neutral" />
{/if}
