<script lang="ts">
  import type { BackupResponse } from '$contract'
  import { formatMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'

  let { backup }: { backup: BackupResponse } = $props()

  const t = $derived(i18n.t.backup)
  const { folder, lastAt, pendingChanges, isRunning, error, isSameDisk } = $derived(backup)

  const state = $derived.by(() => {
    if (isRunning) return t.running
    if (pendingChanges > 0) return t.pending(pendingChanges)
    return lastAt ? t.upToDate : t.nothingToCopy
  })
</script>

<div class="flex flex-col gap-1">
  <p role="status">
    <span class="font-semibold">{state}</span>
    {#if lastAt}<span class="text-ink-muted">{t.lastCopy(formatMoment(lastAt))}</span>{/if}
  </p>
  {#if error && !isRunning}
    <p role="alert" class="font-semibold text-danger">{t.failed(i18n.t.errors[error])}</p>
  {/if}
  {#if folder && isSameDisk}<p class="text-ink-muted">{t.sameDisk}</p>{/if}
</div>
