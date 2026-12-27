<script lang="ts">
  import { Copy, RefreshCw, Trash2 } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { scrollArea } from '$shared/keyboard/arrows'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { clickShortcut } from '$shared/keyboard/shortcuts'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import KeyBadge from '$shared/ui/KeyBadge.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { clearLogs, getLogs, type LogFilter } from './api'
  import { toPlainText } from './format'
  import LogRow from './LogRow.svelte'

  const t = $derived(i18n.t.logs)

  const sourceOptions: { value: LogFilter['source']; label: string; digit: PlaceDigit }[] = $derived([
    { value: 'all', label: t.sources.all, digit: '1' },
    { value: 'frontend', label: t.sources.frontend, digit: '3' },
    { value: 'backend', label: t.sources.backend, digit: '5' },
  ])

  const filter: LogFilter = $state({ source: 'all', onlyErrors: false })
  let logs = $state(getLogs({ source: 'all', onlyErrors: false }))
  let copyResult = $state<'copied' | 'copyFailed'>()
  let clearDialog: ConfirmDialog

  function refresh() {
    logs = getLogs(filter)
    copyResult = undefined
  }

  async function copy() {
    const { entries } = await logs
    try {
      await navigator.clipboard.writeText(toPlainText(entries))
      copyResult = 'copied'
    } catch {
      copyResult = 'copyFailed'
    }
  }
</script>

{#snippet copyButton(disabled: boolean)}
  <Button iconOnly="right" Icon={Copy} action="copy" label={t.copy} {disabled} onclick={copy} />
{/snippet}

<Screen hasOwnScroll title={t.title} backHref={hrefTo(paths.settings)}>
  {#snippet actions()}
    <Button iconOnly="right" Icon={RefreshCw} action="refresh" label={t.refresh} onclick={refresh} />
    {#await logs}
      {@render copyButton(true)}
    {:then { entries }}
      {@render copyButton(entries.length === 0)}
    {:catch}
      {@render copyButton(true)}
    {/await}
    <Button
      iconOnly="right"
      Icon={Trash2}
      danger
      action="remove"
      label={t.clear}
      onclick={() => clearDialog.open()}
    />
  {/snippet}

  <div class="flex flex-wrap items-center gap-x-6 gap-y-3">
    <Choice label={t.source} options={sourceOptions} bind:value={filter.source} onchange={refresh} />
    <label class="flex items-center gap-2 py-2 font-semibold">
      <KeyBadge keys={['7']} />
      <input
        type="checkbox"
        class="size-5 accent-primary"
        bind:checked={filter.onlyErrors}
        onchange={refresh}
        {@attach clickShortcut(['7'], t.onlyErrors)}
      />
      {t.onlyErrors}
    </label>
    <span role="status" class="ml-auto text-sm text-ink-muted">{copyResult && t[copyResult]}</span>
  </div>

  <main
    class="min-h-0 flex-1 overflow-auto rounded-xl bg-surface shadow-card"
    {@attach scrollArea(i18n.t.keyboard.move)}
  >
    {#await logs}
      <p class="p-5 text-ink-muted">{i18n.t.common.loading}</p>
    {:then { entries, limit }}
      {#if entries.length === 0}
        <p class="p-5 text-ink-muted">{t.empty}</p>
      {:else}
        <ul class="divide-y divide-line text-sm select-text">
          {#each entries as entry, index (index)}
            <LogRow {entry} />
          {/each}
        </ul>
        {#if entries.length === limit}
          <p class="border-t border-line p-4 text-sm text-ink-muted">{t.limited(limit)}</p>
        {/if}
      {/if}
    {:catch error}
      <div class="p-5"><ErrorMessage {error} onretry={refresh} /></div>
    {/await}
  </main>
</Screen>

<ConfirmDialog
  bind:this={clearDialog}
  question={t.clearQuestion}
  warning={t.clearWarning}
  confirmLabel={t.clearConfirm}
  action={clearLogs}
  onsuccess={refresh}
/>
