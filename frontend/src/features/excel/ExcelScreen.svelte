<script lang="ts">
  import { FileDown, FileUp } from '@lucide/svelte'
  import type { ExcelImportResult } from '$contract'
  import { dayBefore } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { exportProducts, readFile, saveFile } from './api'
  import ImportForm from './ImportForm.svelte'

  const t = $derived(i18n.t.excel)

  let chosen = $state.raw<{ name: string; content: string }>()
  let result = $state.raw<ExcelImportResult>()
  let exportError = $state.raw<unknown>()
  let readError = $state.raw<unknown>()
  let exported = $state<string>()
  let isExporting = $state(false)
  let fileInput: HTMLInputElement

  async function runExport() {
    if (isExporting) return
    isExporting = true
    exported = undefined
    exportError = undefined
    try {
      const name = t.productsFile(dayBefore(0))
      saveFile(await exportProducts(), name)
      exported = name
    } catch (cause) {
      exportError = cause
    } finally {
      isExporting = false
    }
  }

  async function choose({ currentTarget }: Event & { currentTarget: HTMLInputElement }) {
    const file = currentTarget.files?.[0]
    if (!file) return
    readError = undefined
    try {
      chosen = { name: file.name, content: await readFile(file) }
      result = undefined
    } catch (cause) {
      chosen = undefined
      readError = cause
    } finally {
      // Otherwise choosing the same file again does nothing, as after saving it in Excel.
      currentTarget.value = ''
    }
  }

  function finish(imported: ExcelImportResult) {
    result = imported
    chosen = undefined
  }
</script>

<Screen isForm title={t.title} backHref={hrefTo(paths.inventory)}>
  <main class="flex max-w-5xl flex-col gap-5">
    {#if chosen}
      <ImportForm file={chosen} onother={() => fileInput.click()} onimported={finish} />
    {:else}
      {#if result}
        <div role="status" class="flex flex-col gap-1 text-lg">
          <p class="font-semibold">{t.done(result.created, result.changed)}</p>
          <p class="text-ink-muted">{t.copyKept}</p>
        </div>
        <div {@attach focusFirst}><Button primary isDefault label={t.goToInventory} href={hrefTo(paths.inventory)} /></div>
      {/if}
      <section class="flex flex-col items-start gap-3 rounded-xl bg-surface p-5 shadow-card">
        <h2 class="text-lg font-bold">{t.export}</h2>
        <p class="text-ink-muted">{t.exportExplanation}</p>
        <Button digit="1" Icon={FileDown} label={t.exportProducts} onclick={runExport} />
        <p role="status" class={['font-semibold', !exported && !isExporting && 'hidden']}>
          {isExporting ? t.exporting : exported && t.saved(exported)}
        </p>
        {#if exportError}<ErrorMessage error={exportError} />{/if}
      </section>
      <section class="flex flex-col items-start gap-3 rounded-xl bg-surface p-5 shadow-card">
        <h2 class="text-lg font-bold">{t.import}</h2>
        <p class="text-ink-muted">{t.importExplanation}</p>
        <Button digit="2" Icon={FileUp} label={t.chooseFile} onclick={() => fileInput.click()} />
        {#if readError}<ErrorMessage error={readError} />{/if}
      </section>
    {/if}
    <input bind:this={fileInput} type="file" accept=".xlsx,.xlsm,.xls" hidden aria-label={t.chooseFile} onchange={choose} />
  </main>
</Screen>
