<script lang="ts">
  import { tick } from 'svelte'
  import type { InvoiceCustomer } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { requestInvoice } from './api'
  import { parseCuit } from './cuit'

  type Props = {
    saleId: string
    /** Runs when the invoice was asked for. */
    ondone: () => void
  }

  let { saleId, ondone }: Props = $props()

  /** The numbers that ARCA gives to each document: internal/arca/invoices.go. */
  const DOC_CUIT = 80
  const DOC_DNI = 96
  const DOC_NONE = 99

  /** Those of ARCA for the IVA. A customer with a CUIT is almost always one of these. */
  const FINAL_CONSUMER = 5
  const CONDITIONS_WITH_CUIT = [1, 6, 4, FINAL_CONSUMER]

  const MAX_TEXT_CHARS = 200

  const t = $derived(i18n.t.invoices)
  const formId = $props.id()

  let dialog: Dialog
  let form: HTMLFormElement
  let kind = $state<'none' | 'dni' | 'cuit'>('none')
  let docText = $state('')
  let name = $state('')
  let address = $state('')
  // A choice is between texts.
  let condition = $state(String(CONDITIONS_WITH_CUIT[0]))
  let submitted = $state(false)
  let error = $state.raw<unknown>()
  let isAsking = false

  const docNumber = $derived.by(() => {
    if (kind === 'cuit') return Number(parseCuit(docText)) || undefined
    const digits = docText.replace(/[\s.]/g, '')
    return /^\d{6,8}$/.test(digits) ? Number(digits) : undefined
  })
  const docError = $derived.by(() => {
    if (docText.trim() === '') return i18n.t.common.required
    if (docNumber) return undefined
    return kind === 'cuit' ? t.invalidCuit : t.invalidDni
  })
  const nameError = $derived(name.trim() === '' ? i18n.t.common.required : undefined)

  export async function open() {
    kind = 'none'
    docText = name = address = ''
    condition = String(CONDITIONS_WITH_CUIT[0])
    submitted = false
    error = undefined
    dialog.open()
    await tick()
    form.querySelector<HTMLElement>('input:checked')?.focus()
  }

  function customerOf(): InvoiceCustomer | undefined {
    if (kind === 'none') return { docType: DOC_NONE, docNumber: 0, condition: FINAL_CONSUMER, name: '', address: '' }
    if (!docNumber || nameError) return undefined
    return {
      docType: kind === 'cuit' ? DOC_CUIT : DOC_DNI,
      docNumber,
      condition: kind === 'cuit' ? Number(condition) : FINAL_CONSUMER,
      name,
      address,
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    const customer = customerOf()
    if (!customer) return focusFirstError(form)
    if (isAsking) return
    isAsking = true
    error = undefined
    try {
      await requestInvoice(saleId, customer)
      dialog.close()
      ondone()
    } catch (cause) {
      error = cause
    } finally {
      isAsking = false
    }
  }
</script>

<Dialog bind:this={dialog} title={t.confirm}>
  <form
    id={formId}
    bind:this={form}
    onsubmit={submit}
    class="mt-2 flex flex-col gap-4"
    {@attach moveInForm(i18n.t.keyboard.move)}
  >
    <Choice
      label={t.customer}
      options={[
        { value: 'none', label: t.finalConsumer, digit: '7' },
        { value: 'dni', label: t.withDni, digit: '8' },
        { value: 'cuit', label: t.withCuit, digit: '9' },
      ]}
      bind:value={kind}
    />
    {#if kind !== 'none'}
      <div class="grid grid-cols-2 items-start gap-4">
        <TextField
          digit="4"
          label={kind === 'cuit' ? t.cuit : t.dni}
          hint={kind === 'cuit' ? t.cuitHint : undefined}
          numeric
          bind:value={docText}
          error={submitted ? docError : undefined}
        />
        <TextField
          digit="5"
          label={t.customerName}
          maxlength={MAX_TEXT_CHARS}
          bind:value={name}
          error={submitted ? nameError : undefined}
        />
      </div>
      <TextField digit="6" label={t.address} maxlength={MAX_TEXT_CHARS} bind:value={address} />
      {#if kind === 'cuit'}
        <Choice
          label={t.condition}
          options={CONDITIONS_WITH_CUIT.map((value) => ({ value: String(value), label: t.conditions[value] }))}
          bind:value={condition}
        />
      {/if}
    {/if}
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary digit="3" submits={formId} label={t.confirm} />
  {/snippet}
</Dialog>
