<script lang="ts">
  import type { InvoiceSettings } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import AccessCard from './AccessCard.svelte'
  import { getInvoiceSettings } from './api'
  import BusinessForm from './BusinessForm.svelte'
  import InvoiceHelp from './InvoiceHelp.svelte'

  let settings = $state.raw<InvoiceSettings>()
  let error = $state.raw<unknown>()
  let hasChanges = $state(false)
  let leaveDialog: ConfirmDialog

  const backHref = hrefTo(paths.invoices)

  async function load() {
    try {
      settings = await getInvoiceSettings()
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()
</script>

<Screen
  isForm
  title={i18n.t.invoices.configure.title}
  {backHref}
  onback={hasChanges ? () => leaveDialog.open() : undefined}
>
  {#snippet actions()}<InvoiceHelp />{/snippet}

  <main class="flex max-w-3xl flex-col gap-5">
    {#if error}
      <ErrorMessage {error} onretry={load} />
    {:else if !settings}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else}
      <BusinessForm {settings} onsave={load} bind:hasChanges />
      <AccessCard hasIssuer={settings.condition !== ''} />
    {/if}
  </main>
</Screen>

<ConfirmDialog
  bind:this={leaveDialog}
  question={i18n.t.common.leaveQuestion}
  warning={i18n.t.invoices.configure.leaveWarning}
  confirmLabel={i18n.t.common.leaveConfirm}
  action={async () => {}}
  onsuccess={() => (location.hash = backHref)}
/>
