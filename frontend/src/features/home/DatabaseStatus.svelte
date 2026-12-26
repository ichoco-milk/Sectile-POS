<script lang="ts">
  import { damage } from '$shared/api/damage.svelte'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import { getHealth } from './api'

  const t = $derived(i18n.t)

  let health = $state(getHealth())
</script>

<div class="flex items-center gap-3 text-sm">
  <p role="status">
    {#await health}
      <span class="text-ink-muted">{t.home.databaseConnecting}</span>
    {:then}
      <span class="text-ink-muted">{t.home.databaseReady}</span>
    {:catch error}
      <span class="font-semibold text-danger">{errorText(error)}</span>
    {/await}
  </p>
  {#await health catch}
    <Button action="refresh" label={t.common.retry} onclick={() => (health = getHealth())} />
    <!-- BackupNotice leads there too. -->
    {#if !damage.isFound}<Button label={t.home.recover} href={hrefTo(paths.backup)} />{/if}
  {/await}
</div>
