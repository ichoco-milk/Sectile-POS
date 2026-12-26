<script lang="ts">
  import type { InvoiceSummary } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { requestCredit } from './api'

  type Props = {
    /** The one that it undoes. */
    invoice: InvoiceSummary
    ondone: () => void
  }

  let { invoice, ondone }: Props = $props()

  const t = $derived(i18n.t.invoices)

  let dialog: ConfirmDialog

  export const open = () => dialog.open()
</script>

<ConfirmDialog
  bind:this={dialog}
  danger={false}
  question={t.creditQuestion}
  warning={t.creditWarning(`${invoice.letter} ${invoice.number}`)}
  confirmLabel={t.creditConfirm}
  action={() => requestCredit(invoice.id)}
  onsuccess={ondone}
/>
