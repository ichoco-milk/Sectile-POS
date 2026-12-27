<script lang="ts" module>
  /** The version that the user left for later. It is offered again when the app is opened again. */
  let postponed = $state<string>()
</script>

<script lang="ts">
  import { X } from '@lucide/svelte'
  import type { Update } from '$contract'
  import { appWindow, openPage } from '$shared/appWindow'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { getUpdate, installUpdate } from './api'

  const t = $derived(i18n.t.updates)

  let update = $state.raw<Update | null>(null)
  let dialog = $state<ConfirmDialog>()

  const offered = $derived(update?.version === postponed ? null : update)

  // Nobody needs it to sell, so if it fails there is nothing to say.
  getUpdate().then(
    (found) => (update = found),
    () => {},
  )
</script>

<!-- It never takes the focus, because whoever opens the app may be scanning. -->
{#if offered}
  <section
    aria-label={t.available(offered.version)}
    class="fixed right-6 bottom-6 z-20 w-104 max-w-[calc(100%-3rem)] rounded-xl border-2 border-accent bg-raised p-4 shadow-lg"
  >
    <div class="flex items-start gap-3">
      <div role="status" class="flex-1">
        <p class="font-semibold">{t.available(offered.version)}</p>
        <p class="text-sm text-ink-muted">{offered.canInstall ? t.installHelp : t.downloadHelp}</p>
      </div>
      <Button action="leaveForm" iconOnly="right" Icon={X} label={t.later} onclick={() => (postponed = offered.version)} />
    </div>
    <div class="mt-3 flex flex-wrap justify-end gap-2">
      <Button action="seeChanges" label={t.seeChanges} onclick={() => openPage(offered.pageUrl)} />
      {#if offered.canInstall}
        <Button primary action="update" label={t.update} onclick={() => dialog?.open()} />
      {/if}
    </div>
  </section>
  <ConfirmDialog
    bind:this={dialog}
    question={t.question(offered.version)}
    warning={t.warning}
    progress={t.progress}
    confirmLabel={t.update}
    danger={false}
    action={installUpdate}
    onsuccess={() => appWindow.close()}
  />
{/if}
