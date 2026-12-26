<script lang="ts">
  import { SkipForward } from '@lucide/svelte'
  import type { ProductConflict, ReviewResponse, VariableConflict } from '$contract'
  import { onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getReview } from './api'
  import ProductComparison from './ProductComparison.svelte'
  import VariableComparison from './VariableComparison.svelte'

  type Conflict = VariableConflict | ProductConflict

  const t = $derived(i18n.t.review)

  let review = $state.raw<ReviewResponse>()
  let error = $state<unknown>()
  /** How many of the list the user left for later. */
  let position = $state(0)
  /** What the user is deciding. It stays as they are seeing it, whatever arrives meanwhile. */
  let current = $state.raw<Conflict>()
  let isSettledElsewhere = $state(false)

  // The variables come first, because each one changes the prices of many products.
  const list = $derived<Conflict[]>(review ? [...review.variables, ...review.products] : [])

  const idOf = (conflict: Conflict) =>
    ('variables' in conflict ? conflict.variables : conflict.products).map(({ id }) => id).join()

  /** Shows the conflict of a place, or the first one after the last. */
  function show(place: number) {
    position = place < list.length ? place : 0
    current = list[position]
  }

  async function load() {
    try {
      review = await getReview()
      error = undefined
    } catch (cause) {
      error = cause
    }
  }

  async function start() {
    await load()
    show(0)
  }

  async function next(isElsewhere: boolean) {
    isSettledElsewhere = isElsewhere
    await load()
    show(position)
  }

  onArrival(async () => {
    await load()
    const place = current ? list.findIndex((conflict) => idOf(conflict) === idOf(current!)) : 0
    if (place >= 0 && current) {
      position = place
      return
    }
    isSettledElsewhere = current !== undefined
    show(position)
  })

  void start()
</script>

<Screen
  isForm
  hasOwnScroll
  title={current ? t.position(position + 1, list.length, review?.hasMore ?? false) : t.title}
  backHref={hrefTo(paths.home)}
>
  {#snippet actions()}
    {#if list.length > 1}
      <Button iconOnly="right" action="skip" Icon={SkipForward} label={t.later} onclick={() => show(position + 1)} />
    {/if}
  {/snippet}
  <main class="flex min-h-0 flex-1 flex-col gap-4">
    {#if isSettledElsewhere}<p role="status" class="text-ink-muted">{t.settledElsewhere}</p>{/if}
    {#if error}
      <ErrorMessage {error} onretry={start} />
    {:else if !review}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else if !current}
      <p role="status" class="text-lg">{t.nothing}</p>
    {:else}
      {#key current}
        {#if 'variables' in current}
          <VariableComparison conflict={current} ondecided={next} />
        {:else}
          <ProductComparison conflict={current} ondecided={next} />
        {/if}
      {/key}
    {/if}
  </main>
</Screen>
