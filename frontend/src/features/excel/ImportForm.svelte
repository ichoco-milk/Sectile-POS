<script lang="ts">
  import type { ExcelField, ExcelImportResult, ExcelInput, ExcelPreview, ExcelSameNames, ExcelUpload } from '$contract'
  import { ApiError } from '$shared/api/client'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst, moveInForm } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import { importProducts, previewImport } from './api'
  import ProgressDialog from './ProgressDialog.svelte'
  import RowList from './RowList.svelte'
  import SelectField from './SelectField.svelte'

  type Props = {
    /** One, or the parts of a list. */
    files: ExcelUpload[]
    /** Asks for others. */
    onother: () => void
    onimported: (result: ExcelImportResult) => void
  }

  let { files, onother, onimported }: Props = $props()

  const FIELDS: ExcelField[] = ['barcode', 'name', 'cost', 'price', 'quantity']
  /** For a detail that is in no column. */
  const NOWHERE = -1

  const t = $derived(i18n.t.excel)
  const formId = $props.id()

  let sheet = $state('')
  /** Null while the titles are right. */
  let columns = $state.raw<ExcelInput['columns']>(null)
  let sameNames = $state<ExcelSameNames | ''>('')
  let stock = $state<'keep' | 'count'>('keep')

  let preview = $state.raw<ExcelPreview>()
  let error = $state.raw<unknown>()
  let isLoading = $state(false)
  let isImporting = $state(false)
  let submitted = $state(false)
  let form = $state<HTMLFormElement>()

  const input = $derived<ExcelInput>({
    files: files.map(({ id }) => id),
    sheet,
    columns,
    sameNames: sameNames || null,
    countsStock: stock === 'count',
  })

  // Other files have other columns, and other answers.
  $effect.pre(() => {
    void files
    sheet = ''
    columns = null
    sameNames = ''
    stock = 'keep'
    submitted = false
    preview = undefined
  })

  // A response that arrives after a newer request is ignored.
  let lastRequest = 0

  async function load(wanted: ExcelInput) {
    const request = ++lastRequest
    isLoading = true
    try {
      const response = await previewImport(wanted)
      if (request !== lastRequest) return
      preview = response
      error = undefined
    } catch (cause) {
      if (request === lastRequest) error = cause
    } finally {
      if (request === lastRequest) isLoading = false
    }
  }

  $effect(() => void load(input))

  const count = $derived(preview ? preview.newCount + preview.changedCount : 0)
  const isMissingAnswer = $derived(preview !== undefined && preview.sameNameCount > 0 && sameNames === '')

  const columnOptions = $derived([
    { value: NOWHERE, label: t.nowhere },
    ...(preview?.columns.map(({ index, letters, title, example }) => ({
      value: index,
      label: t.column(letters, title, example),
    })) ?? []),
  ])

  /** Puts a detail in a column. The one that had it goes nowhere. */
  function place(field: ExcelField, column: number) {
    const others = Object.entries(preview!.chosen).filter(([other, index]) => other !== field && index !== column)
    columns = Object.fromEntries(column === NOWHERE ? others : [...others, [field, column]])
  }

  function chooseSheet(name: string) {
    sheet = name
    columns = null
  }

  async function run(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (isMissingAnswer) return focusFirstError(form!)
    if (!preview || isImporting || isLoading || count === 0) return
    isImporting = true
    error = undefined
    try {
      onimported(await importProducts(input, preview.digest))
    } catch (cause) {
      // Then what it does is another thing, and the user has to see it.
      if (cause instanceof ApiError && cause.code === 'import_changed') await load(input)
      error = cause
    } finally {
      isImporting = false
    }
  }
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
  <div class="min-w-0">
    <h2 class="truncate text-lg font-bold">{files.length === 1 ? files[0].name : t.files(files.length)}</h2>
    {#if files.length > 1}<p class="line-clamp-2 text-sm text-ink-muted">{files.map(({ name }) => name).join(', ')}</p>{/if}
  </div>
  <Button digit="2" label={t.otherFile} onclick={onother} />
</div>

{#if !preview}
  {#if error}
    <ErrorMessage {error} />
  {:else}
    <p role="status" class="text-ink-muted">{t.reading}</p>
  {/if}
{:else}
  <form
    bind:this={form}
    id={formId}
    onsubmit={run}
    class="flex flex-col gap-5"
    {@attach moveInForm(i18n.t.keyboard.move)}
    {@attach focusFirst}
  >
    {#if !preview.isExported}
      <section class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card">
        <p>{t.columnsExplanation}</p>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-4">
          {#if preview.sheets.length > 1}
            <SelectField
              label={t.sheet}
              options={preview.sheets.map((name) => ({ value: name, label: name }))}
              bind:value={() => preview!.sheet, chooseSheet}
            />
          {/if}
          {#each FIELDS as field (field)}
            <SelectField
              label={t.fields[field]}
              options={columnOptions}
              bind:value={() => preview!.chosen[field] ?? NOWHERE, (column) => place(field, column)}
            />
          {/each}
        </div>
      </section>
    {/if}

    {#if preview.sameNameCount > 0}
      <Choice
        label={t.sameNames(preview.sameNameCount)}
        options={[
          { value: 'update', label: t.sameNamesUpdate },
          { value: 'create', label: t.sameNamesCreate },
          { value: 'skip', label: t.sameNamesSkip },
        ]}
        bind:value={sameNames}
        hint={t.sameNamesHelp}
        error={submitted && isMissingAnswer ? t.chooseSameNames : undefined}
      />
    {/if}
    {#if !preview.isExported && preview.otherStockCount > 0}
      <Choice
        label={t.otherStock(preview.otherStockCount)}
        options={[
          { value: 'keep', label: t.keepStock },
          { value: 'count', label: t.countStock },
        ]}
        bind:value={stock}
        hint={t.otherStockHelp}
      />
    {/if}

    <div class="flex flex-col gap-1">
      <p class="text-lg font-semibold" role="status">{t.summary(preview)}</p>
      {#if preview.changedVariables.length > 0}
        <p class="text-warning">{t.changedVariables(preview.changedVariables)}</p>
      {/if}
      {#if preview.isExported}<p class="text-ink-muted">{t.stockExplanation}</p>{/if}
    </div>
    {#if error}<ErrorMessage {error} />{/if}
    <div class="flex flex-wrap gap-3">
      {#if count > 0 || isMissingAnswer}
        <Button primary submits={formId} label={count > 0 ? t.importCount(count) : t.importAll} />
      {/if}
      <Button label={i18n.t.common.cancel} href={hrefTo(paths.inventory)} />
    </div>
  </form>

  <RowList {preview} {files} />
{/if}

{#if isImporting}<ProgressDialog title={t.importing} explanation={t.importingExplanation} />{/if}
