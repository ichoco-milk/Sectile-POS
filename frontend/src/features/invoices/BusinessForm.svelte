<script lang="ts">
  import {
    IssuerConditionMonotributo,
    IssuerConditionRegistered,
    IssuerConditionUnknown,
    type InvoiceSettings,
  } from '$contract'
  import { formatForField, MAX_CENTS, parseCents } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Field, { boxClass, focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { saveInvoiceSettings } from './api'
  import { formatCuit, parseCuit } from './cuit'

  type Props = {
    settings: InvoiceSettings
    /** Runs when they were saved. */
    onsave: () => void
    /** Whether something would be lost by leaving. */
    hasChanges?: boolean
  }

  let { settings, onsave, hasChanges = $bindable(false) }: Props = $props()

  const MAX_TEXT_CHARS = 200
  /** Those of internal/arca/invoices.go that a shop can have for almost everything that it sells. */
  const VAT_RATES = [2_100, 1_050, 0, -1]

  const t = $derived(i18n.t.invoices.configure)
  const formId = $props.id()

  // What is written is not lost if the settings are loaded again.
  // svelte-ignore state_referenced_locally
  const saved = settings
  let condition = $state(saved.condition)
  let cuitText = $state(formatCuit(saved.cuit))
  let name = $state(saved.name)
  let address = $state(saved.address)
  let grossIncome = $state(saved.grossIncome)
  let startedOn = $state(saved.startedOn)
  let identifyText = $state(formatForField(saved.identifyFromCents))
  // A choice is between texts.
  let vat = $state(String(saved.defaultVatBasisPoints))

  const written = $derived(
    JSON.stringify([condition, cuitText, name, address, grossIncome, startedOn, identifyText, vat]),
  )
  // svelte-ignore state_referenced_locally
  let kept = $state(written)
  $effect(() => {
    hasChanges = written !== kept
  })

  let form: HTMLFormElement
  let submitted = $state(false)
  let isSaving = false
  let wasSaved = $state(false)
  let error = $state.raw<unknown>()

  const cuit = $derived(parseCuit(cuitText))
  const identifyFromCents = $derived(parseCents(identifyText))

  const required = (text: string) => (submitted && text.trim() === '' ? i18n.t.common.required : undefined)
  const identifyError = $derived.by(() => {
    if (identifyFromCents === null) return i18n.t.common.required
    if (!identifyFromCents) return i18n.t.common.invalidNumber
    return identifyFromCents > MAX_CENTS ? i18n.t.common.tooLarge : undefined
  })

  const vatLabel = (basisPoints: number) =>
    basisPoints < 0 ? t.exempt : `${(basisPoints / 100).toLocaleString(i18n.language)} %`

  async function save(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    wasSaved = false
    const isWhole = [name, address, grossIncome, startedOn].every((text) => text.trim() !== '')
    if (condition === IssuerConditionUnknown || !cuit || !isWhole || !identifyFromCents || identifyError) {
      return focusFirstError(form)
    }
    if (isSaving) return
    isSaving = true
    const sent = written
    error = undefined
    try {
      await saveInvoiceSettings({
        condition,
        cuit,
        name,
        address,
        grossIncome,
        startedOn,
        identifyFromCents,
        defaultVatBasisPoints: Number(vat),
      })
      kept = sent
      wasSaved = true
      onsave()
    } catch (cause) {
      error = cause
    } finally {
      isSaving = false
    }
  }
</script>

<form
  id={formId}
  bind:this={form}
  onsubmit={save}
  class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card"
  {@attach moveInForm(i18n.t.keyboard.move)}
>
  <h2 class="text-lg font-bold">{t.business}</h2>
  <p class="text-ink-muted">{t.businessExplanation}</p>
  <Choice
    label={t.issuerCondition}
    options={[
      { value: IssuerConditionMonotributo, label: t.issuerConditions.monotributo, digit: '1' },
      { value: IssuerConditionRegistered, label: t.issuerConditions.registered, digit: '2' },
    ]}
    bind:value={condition}
    hint={t.issuerConditionHint}
    error={submitted && condition === IssuerConditionUnknown ? t.chooseCondition : undefined}
  />
  <div class="grid grid-cols-3 items-start gap-4">
    <TextField
      digit="7"
      label={i18n.t.invoices.cuit}
      numeric
      bind:value={cuitText}
      error={submitted && !cuit ? i18n.t.invoices.invalidCuit : undefined}
    />
    <TextField digit="8" label={t.name} maxlength={MAX_TEXT_CHARS} bind:value={name} error={required(name)} />
    <Field digit="9" label={t.startedOn} error={required(startedOn)}>
      {#snippet control(props)}
        <span class={boxClass}>
          <input {...props} type="date" bind:value={startedOn} class="w-full min-w-0 bg-transparent py-2 outline-none" />
        </span>
      {/snippet}
    </Field>
    <TextField
      digit="4"
      label={i18n.t.invoices.address}
      maxlength={MAX_TEXT_CHARS}
      bind:value={address}
      error={required(address)}
    />
    <TextField
      digit="5"
      label={t.grossIncome}
      maxlength={MAX_TEXT_CHARS}
      bind:value={grossIncome}
      error={required(grossIncome)}
    />
    <TextField
      digit="6"
      label={t.identifyFrom}
      prefix="$"
      numeric
      status={t.identifyFromHint}
      bind:value={identifyText}
      error={submitted ? identifyError : undefined}
    />
  </div>
  {#if condition === IssuerConditionRegistered}
    <Choice
      label={t.defaultVat}
      options={VAT_RATES.map((value) => ({ value: String(value), label: vatLabel(value) }))}
      bind:value={vat}
      hint={t.defaultVatHint}
    />
  {/if}
  {#if error}<ErrorMessage {error} />{/if}
  <div class="flex items-center justify-end gap-4">
    <span role="status" class="text-ink-muted">{wasSaved ? t.saved : ''}</span>
    <Button primary digit="3" submits={formId} label={i18n.t.common.save} />
  </div>
</form>
