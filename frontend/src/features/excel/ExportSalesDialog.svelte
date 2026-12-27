<script lang="ts">
  import { dayBefore } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Field, { boxClass, type ControlProps } from '$shared/ui/Field.svelte'
  import { exportSales, saveFile } from './api'

  const t = $derived(i18n.t.excel.sales)
  const formId = $props.id()

  let dialog: Dialog
  let first = $state('')
  let last = $state('')
  let isExporting = $state(false)
  let error = $state.raw<unknown>()

  const today = $derived(dayBefore(0))
  const isBackwards = $derived(first !== '' && last !== '' && first > last)

  /** Opens it with the days of the month of that one, until that day. */
  export function open(day: string) {
    first = `${day.slice(0, 8)}01`
    last = day
    error = undefined
    dialog.open()
  }

  async function run(event: SubmitEvent) {
    event.preventDefault()
    if (isExporting || isBackwards || !first || !last) return
    isExporting = true
    error = undefined
    try {
      saveFile(await exportSales(first, last), t.file(first, last))
      dialog.close()
    } catch (cause) {
      error = cause
    } finally {
      isExporting = false
    }
  }
</script>

<Dialog bind:this={dialog} title={t.title} isBusy={isExporting}>
  <form id={formId} onsubmit={run} class="flex flex-col gap-4">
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
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary isDefault submits={formId} label={t.export} />
  {/snippet}
</Dialog>
