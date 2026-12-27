<script lang="ts">
  import { FileDown, FileUp } from '@lucide/svelte'
  import { onDestroy } from 'svelte'
  import type { ExcelImportResult, ExcelUpload } from '$contract'
  import { dayBefore } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { deleteUploads, exportProducts, saveFile, uploadFile } from './api'
  import ImportForm from './ImportForm.svelte'
  import ProgressDialog from './ProgressDialog.svelte'
  import SplitField from './SplitField.svelte'
  import { readSplit, type SplitKind } from './split'

  const t = $derived(i18n.t.excel)
  const formId = $props.id()

  let chosen = $state.raw<ExcelUpload[]>([])
  let result = $state.raw<ExcelImportResult>()
  let exportError = $state.raw<unknown>()
  let readError = $state.raw<unknown>()
  let exported = $state.raw<{ name: string; isZip: boolean }>()
  /** What stops the export that is running. */
  let exporting = $state.raw<AbortController>()
  let isReading = $state(false)
  let splitKind = $state<SplitKind>('one')
  let rows = $state('10.000')
  let submitted = $state(false)
  let isGone = false
  let form = $state<HTMLFormElement>()
  let fileInput: HTMLInputElement

  onDestroy(() => {
    isGone = true
    exporting?.abort()
    deleteUploads(chosen)
  })

  async function runExport(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    const split = readSplit(splitKind, rows)
    if (!split) return focusFirstError(form!)
    if (exporting) return
    const { signal } = (exporting = new AbortController())
    exported = undefined
    exportError = undefined
    try {
      const { content, extension } = await exportProducts(split, signal)
      if (signal.aborted) return
      const name = t.productsFile(dayBefore(0)) + extension
      saveFile(content, name)
      exported = { name, isZip: extension === '.zip' }
    } catch (cause) {
      if (!signal.aborted) exportError = cause
    } finally {
      exporting = undefined
    }
  }

  async function choose({ currentTarget }: Event & { currentTarget: HTMLInputElement }) {
    // The parts of a list say which one they are in their names.
    const files = [...(currentTarget.files ?? [])].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))
    // Otherwise choosing the same file again does nothing, as after saving it in Excel.
    currentTarget.value = ''
    if (files.length === 0 || isReading) return
    isReading = true
    readError = undefined
    deleteUploads(chosen)
    chosen = []
    const uploads: ExcelUpload[] = []
    try {
      for (const file of files) uploads.push(...(await uploadFile(file)))
      if (isGone) return deleteUploads(uploads)
      chosen = uploads
      result = undefined
    } catch (cause) {
      deleteUploads(uploads)
      readError = cause
    } finally {
      isReading = false
    }
  }

  function finish(imported: ExcelImportResult) {
    result = imported
    deleteUploads(chosen)
    chosen = []
  }
</script>

<Screen isForm title={t.title} backHref={hrefTo(paths.inventory)}>
  <main class="flex max-w-5xl flex-col gap-5">
    {#if chosen.length > 0}
      <ImportForm files={chosen} onother={() => fileInput.click()} onimported={finish} />
    {:else if isReading}
      <p role="status" class="text-ink-muted">{t.reading}</p>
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
        <form bind:this={form} id={formId} onsubmit={runExport} class="flex flex-col gap-3">
          <SplitField bind:kind={splitKind} bind:rows isChecked={submitted} />
        </form>
        <Button digit="1" Icon={FileDown} label={t.exportProducts} submits={formId} />
        {#if exported}<p role="status" class="font-semibold">{t.saved(exported.name, exported.isZip)}</p>{/if}
        {#if exportError}<ErrorMessage error={exportError} />{/if}
      </section>
      <section class="flex flex-col items-start gap-3 rounded-xl bg-surface p-5 shadow-card">
        <h2 class="text-lg font-bold">{t.import}</h2>
        <p class="text-ink-muted">{t.importExplanation}</p>
        <Button digit="2" Icon={FileUp} label={t.chooseFile} onclick={() => fileInput.click()} />
        {#if readError}<ErrorMessage error={readError} />{/if}
      </section>
    {/if}
    <input
      bind:this={fileInput}
      type="file"
      multiple
      accept=".xlsx,.xlsm,.xls,.zip"
      hidden
      aria-label={t.chooseFile}
      onchange={choose}
    />
  </main>
</Screen>

{#if exporting}
  <ProgressDialog title={t.exporting} explanation={t.exportingExplanation} oncancel={() => exporting?.abort()} />
{/if}
