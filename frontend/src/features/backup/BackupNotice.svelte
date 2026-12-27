<script lang="ts">
  import type { BackupResponse } from '$contract'
  import { damage } from '$shared/api/damage.svelte'
  import { formatMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Notice from '$shared/ui/Notice.svelte'
  import { getBackup } from './api'

  const DAY_MS = 24 * 60 * 60 * 1000

  const t = $derived(i18n.t.backup)

  let backup = $state.raw<BackupResponse>()

  const isDamaged = $derived(damage.isFound || (backup?.isDamaged ?? false))

  /** What the user has to solve, if something is damaged or would be lost with this PC. */
  const problem = $derived(isDamaged ? t.damaged : backup && riskOf(backup))

  // If it fails, the screen already says that there is no database.
  getBackup().then(
    (loaded) => (backup = loaded),
    () => {},
  )

  function riskOf({ folder, lastAt, pendingChanges }: BackupResponse): string | undefined {
    if (pendingChanges === 0) return undefined
    if (!folder) return t.noFolder
    if (!lastAt) return t.neverCopied
    return Date.now() - Date.parse(lastAt) > DAY_MS ? t.oldCopy(formatMoment(lastAt)) : undefined
  }
</script>

{#if problem}
  <Notice text={problem} label={t.solve} href={hrefTo(paths.backup)} tone={isDamaged ? 'danger' : 'warning'} />
{/if}
