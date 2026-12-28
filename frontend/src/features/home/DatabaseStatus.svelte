<script lang="ts">
  import { ApiError } from '$shared/api/client'
  import { damage } from '$shared/api/damage.svelte'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { getHealth, startOver } from './api'

  const t = $derived(i18n.t)

  let health = $state(getHealth())
  let startOverDialog: ConfirmDialog

  const codeOf = (error: unknown) => (error instanceof ApiError ? error.code : undefined)
  /** Whether the data is well. An older copy would only lose what came after it. */
  const isWhole = (error: unknown) => ['database_busy', 'database_newer'].includes(codeOf(error) ?? '')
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
  {#await health catch error}
    <Button action="refresh" label={t.common.retry} onclick={() => (health = getHealth())} />
    <!-- BackupNotice leads there too. -->
    {#if !damage.isFound && !isWhole(error)}<Button label={t.home.recover} href={hrefTo(paths.backup)} />{/if}
    {#if codeOf(error) === 'database_missing'}
      <Button danger label={t.home.startOver} onclick={() => startOverDialog.open()} />
    {/if}
  {/await}
</div>

<ConfirmDialog
  bind:this={startOverDialog}
  question={t.home.startOverQuestion}
  warning={t.home.startOverWarning}
  confirmLabel={t.home.startOver}
  action={startOver}
  onsuccess={() => (health = getHealth())}
/>
