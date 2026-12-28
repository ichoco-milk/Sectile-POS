<script lang="ts">
  import { Folder } from '@lucide/svelte'
  import type { BackupCopy, BackupResponse } from '$contract'
  import { network } from '$features/devices'
  import { newestAnswer } from '$shared/answers'
  import { damage } from '$shared/api/damage.svelte'
  import { chooseFolder, hasAppWindow } from '$shared/appWindow'
  import { formatMoment } from '$shared/dates'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { getBackup, getCopies, restoreCopy, setBackupFolder } from './api'
  import BackupSummary from './BackupSummary.svelte'
  import CopyList from './CopyList.svelte'
  import RepairCard from './RepairCard.svelte'

  const t = $derived(i18n.t.backup)
  const formId = $props.id()
  const POLL_MS = 1000

  // Without it, as when the database is damaged, the copies can still be recovered.
  let backup = $state.raw<BackupResponse>()
  let backupError = $state.raw<unknown>()

  const isDamaged = $derived(damage.isFound || (backup?.isDamaged ?? false))

  let folder = $state('')
  let folderError = $state.raw<unknown>()
  let saving = false

  let copies = $state.raw<{ folder: string; list: Promise<BackupCopy[]> }>()
  let toRestore = $state.raw<BackupCopy>()
  let restoreDialog: ConfirmDialog
  /** How many were not beside the last copy that was restored. */
  let missingPhotos = $state(0)

  const showCopies = (folder: string) => (copies = { folder, list: getCopies(folder) })

  const ask = newestAnswer()

  async function loadBackup() {
    const isNewest = ask()
    try {
      const loaded = await getBackup()
      if (!isNewest()) return
      backup = loaded
      backupError = undefined
    } catch (cause) {
      if (!isNewest()) return
      backup = undefined
      backupError = cause
    }
  }

  async function load() {
    await loadBackup()
    folder ||= backup?.folder ?? ''
  }
  void load()

  $effect(() => {
    if (!backup?.isRunning) return
    const timer = window.setInterval(loadBackup, POLL_MS)
    return () => window.clearInterval(timer)
  })

  // Also when a copy ends, because it is one more.
  $effect(() => {
    if (backup?.folder && !backup.isRunning) showCopies(backup.folder)
  })

  async function choose() {
    const chosen = await chooseFolder(t.folderQuestion)
    if (!chosen) return
    folder = chosen
    await save()
  }

  /** Makes a copy in the folder that is written, which is the one for the next ones too. */
  async function save(event?: SubmitEvent) {
    event?.preventDefault()
    if (saving) return
    saving = true
    folderError = undefined
    try {
      if (!backup) {
        const list = await getCopies(folder)
        copies = { folder, list: Promise.resolve(list) }
        return
      }
      await setBackupFolder(folder)
      await loadBackup()
    } catch (cause) {
      folderError = cause
    } finally {
      saving = false
    }
  }

  const restoreWarning = $derived(
    network.current?.isJoined ? `${t.restoreWarning} ${t.restoreInNetwork}` : t.restoreWarning,
  )

  function askToRestore(copy: BackupCopy) {
    toRestore = copy
    restoreDialog.open()
  }

  async function restore() {
    if (!copies || !toRestore) return
    missingPhotos = await restoreCopy(copies.folder, toRestore.name)
  }

  function showRestored() {
    if (missingPhotos === 0) location.hash = hrefTo(paths.inventory)
    else void load()
  }
</script>

<Screen isForm title={t.title} backHref={hrefTo(paths.settings)}>
  <main>
    <form id={formId} onsubmit={save} class="flex max-w-3xl flex-col gap-5" {@attach moveInForm(i18n.t.keyboard.move)}>
      <RepairCard {isDamaged} onrepaired={load} />
      {#if missingPhotos > 0}
        <section role="status" class="flex flex-col gap-2 rounded-xl bg-surface p-4 shadow-card">
          <h2 class="text-lg font-bold">{t.restored}</h2>
          <p>{t.lostPhotos(missingPhotos)} {t.missingPhotos}</p>
        </section>
      {/if}
      <p class="text-ink-muted">{t.explanation}</p>
      <div class="flex items-start gap-3">
        <div class="min-w-0 flex-1">
          <TextField
            digit="7"
            Icon={Folder}
            label={t.folder}
            bind:value={folder}
            error={folderError ? errorText(folderError) : undefined}
          />
        </div>
        <!-- Beside the text box, below the line of its label. -->
        <div class="mt-7 flex gap-3">
          {#if hasAppWindow}<Button digit="8" label={t.choose} onclick={choose} />{/if}
          <Button primary={!isDamaged} digit="3" submits={formId} label={backupError ? t.findCopies : t.copyNow} />
        </div>
      </div>

      {#if backup}
        <BackupSummary {backup} />
      {:else if backupError}
        {#if !isDamaged}<ErrorMessage error={backupError} onretry={load} />{/if}
        <p class="text-ink-muted">{isDamaged ? t.recoverInstead : t.recoverExplanation}</p>
      {/if}

      {#if copies}
        <section class="flex flex-col gap-2">
          <h2 class="text-lg font-bold">{t.restoreTitle}</h2>
          {#await copies.list}
            <p class="text-ink-muted">{i18n.t.common.loading}</p>
          {:then list}
            <CopyList copies={list} onchoose={askToRestore} />
          {:catch error}
            <ErrorMessage {error} onretry={() => copies && showCopies(copies.folder)} />
          {/await}
        </section>
      {/if}
      <p class="text-sm text-ink-muted">{i18n.t.keyboard.placesHint}</p>
    </form>
  </main>
</Screen>

<ConfirmDialog
  bind:this={restoreDialog}
  question={toRestore ? t.restoreQuestion(formatMoment(toRestore.madeAt)) : ''}
  warning={restoreWarning}
  progress={t.restoring}
  confirmLabel={t.restore}
  action={restore}
  onsuccess={showRestored}
/>
