<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getSeparations } from './api'
  import SeparationForm from './SeparationForm.svelte'

  const id = route.params.get('product') ?? ''

  const t = $derived(i18n.t.inventory)

  let loading = $state.raw(getSeparations(id))
</script>

<Screen isForm title={t.separate} backHref={hrefTo(paths.product, { product: id })}>
  <main>
    {#await loading}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:then { revision, separations }}
      {#if separations.length > 0}
        <SeparationForm {id} {revision} {separations} />
      {:else}
        <p role="status" class="text-lg">{t.alreadySeparated}</p>
      {/if}
    {:catch error}
      <ErrorMessage {error} onretry={() => (loading = getSeparations(id))} />
    {/await}
  </main>
</Screen>
