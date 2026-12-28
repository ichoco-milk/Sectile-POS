<script lang="ts">
  import { Printer } from '@lucide/svelte'
  import type { ReceiptSettings } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getReceiptSettings, saveReceiptSettings } from './api'
  import { exampleSale, longExampleSale } from './example'
  import Receipt from './Receipt.svelte'
  import ReceiptForm from './ReceiptForm.svelte'

  const t = $derived(i18n.t.receipts)
  const formId = $props.id()
  const backHref = hrefTo(paths.settings)

  let settings = $state<ReceiptSettings>()
  /** What is saved, to know whether something would be lost. */
  let kept = $state('')
  let error = $state.raw<unknown>()
  let isSaving = false
  let leaveDialog: ConfirmDialog
  let form = $state<ReceiptForm>()
  let example = $state<'short' | 'long'>('short')

  const sale = $derived(example === 'long' ? longExampleSale(t.longExample) : exampleSale(t.exampleName))
  // The images are in it by their IDs.
  const written = $derived(JSON.stringify(settings?.design))
  const hasChanges = $derived(settings !== undefined && written !== kept)

  async function load() {
    try {
      settings = await getReceiptSettings()
      kept = JSON.stringify(settings.design)
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()

  async function save() {
    if (!settings || isSaving) return
    isSaving = true
    const sent = written
    error = undefined
    try {
      await saveReceiptSettings(settings)
      kept = sent
    } catch (cause) {
      error = cause
    } finally {
      isSaving = false
    }
  }
</script>

<Screen isForm hasOwnScroll title={t.settingsTitle} {backHref} onback={hasChanges ? () => leaveDialog.open() : undefined}>
  {#if settings}
    <main
      class="grid min-h-0 flex-1 grid-cols-[minmax(19.5rem,1fr)_minmax(0,28rem)] grid-rows-[minmax(0,1fr)] gap-4 print:block"
    >
      <section aria-label={t.preview} class="flex min-h-0 flex-col gap-2 print:block">
        <div class="print:hidden">
          <Choice
            label={t.example}
            options={[
              { value: 'short', label: t.examples.short },
              { value: 'long', label: t.examples.long },
            ]}
            bind:value={example}
          />
        </div>
        <div class="flex min-h-0 flex-1 overflow-auto p-1 print:block print:overflow-visible print:p-0">
          <div class="m-auto print:m-0">
            <Receipt {sale} {settings} onpick={(id) => form?.edit(id)} />
          </div>
        </div>
      </section>
      <div class="flex min-h-0 flex-col rounded-xl bg-surface shadow-card print:hidden">
        <div class="min-h-0 flex-1 overflow-y-auto p-5">
          <ReceiptForm bind:this={form} id={formId} bind:settings onaccept={save} />
        </div>
        <div class="flex flex-col gap-3 border-t border-line p-4">
          {#if error}<ErrorMessage {error} />{/if}
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Button iconOnly="right" Icon={Printer} label={t.printTest} onclick={() => window.print()} />
            <span role="status" class="mr-auto text-ink-muted">{hasChanges ? t.unsaved : ''}</span>
            <Button primary digit="3" submits={formId} label={i18n.t.common.save} />
          </div>
        </div>
      </div>
    </main>
  {:else if error}
    <ErrorMessage {error} onretry={load} />
  {:else}
    <p class="text-ink-muted">{i18n.t.common.loading}</p>
  {/if}
</Screen>

<ConfirmDialog
  bind:this={leaveDialog}
  question={i18n.t.common.leaveQuestion}
  warning={t.leaveWarning}
  confirmLabel={i18n.t.common.leaveConfirm}
  action={async () => {}}
  onsuccess={() => (location.hash = backHref)}
/>
