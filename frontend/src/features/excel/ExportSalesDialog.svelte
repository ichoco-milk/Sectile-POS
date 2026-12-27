<script lang="ts">
  import { tick } from 'svelte'
  import { dayBefore } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Field, { boxClass, focusFirstError, type ControlProps } from '$shared/ui/Field.svelte'
  import { exportSales, saveFile } from './api'
  import ProgressBar from './ProgressBar.svelte'
  import SplitField from './SplitField.svelte'
  import { readSplit, type SplitKind } from './split'

  const t = $derived(i18n.t.excel.sales)
  const formId = $props.id()

  let dialog: Dialog
  let first = $state('')
  let last = $state('')
  /** What stops the export that is running. */
  let exporting = $state.raw<AbortController>()
  let splitKind = $state<SplitKind>('one')
  let rows = $state('10.000')
  let submitted = $state(false)
  let form = $state<HTMLFormElement>()
  let error = $state.raw<unknown>()

  const today = $derived(dayBefore(0))
  const isBackwards = $derived(first !== '' && last !== '' && first > last)

  /** Opens it with the days of the month of that one, until that day. */
  export function open(day: string) {
    first = `${day.slice(0, 8)}01`
    last = day
    error = undefined
    submitted = false
    dialog.open()
  }

  async function run(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    const split = readSplit(splitKind, rows)
    if (!split) return focusFirstError(form!)
    if (exporting || isBackwards || !first || !last) return
    const { signal } = (exporting = new AbortController())
    error = undefined
    try {
      const { content, extension } = await exportSales(first, last, split, signal)
      if (signal.aborted) return
      saveFile(content, t.file(first, last) + extension)
      dialog.close()
    } catch (cause) {
      if (!signal.aborted) error = cause
    } finally {
      exporting = undefined
    }
    // The button that had the focus was not there meanwhile.
    await tick()
    form?.querySelector('input')?.focus()
  }
</script>

<Dialog bind:this={dialog} title={exporting ? t.exporting : t.title} onclose={() => exporting?.abort()}>
  {#if exporting}
    <p class="mb-6 text-ink-muted">{i18n.t.excel.exportingExplanation}</p>
    <ProgressBar label={t.exporting} />
  {:else}
    <form bind:this={form} id={formId} onsubmit={run} class="flex flex-col gap-4">
      <p class="text-ink-muted">{t.explanation}</p>
      <div class="grid grid-cols-2 gap-4">
        <Field label={t.first}>
          {#snippet control(props: ControlProps)}
            <span class={boxClass}>
              <input {...props} type="date" required max={today} bind:value={first} class="w-full bg-transparent py-2 outline-none" />
            </span>
          {/snippet}
        </Field>
        <Field label={t.last} error={isBackwards ? t.backwards : undefined}>
          {#snippet control(props: ControlProps)}
            <span class={boxClass}>
              <input {...props} type="date" required max={today} bind:value={last} class="w-full bg-transparent py-2 outline-none" />
            </span>
          {/snippet}
        </Field>
      </div>
      <SplitField hasMonths bind:kind={splitKind} bind:rows isChecked={submitted} />
      {#if error}<ErrorMessage {error} />{/if}
    </form>
  {/if}
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    {#if !exporting}<Button primary isDefault submits={formId} label={t.export} />{/if}
  {/snippet}
</Dialog>
