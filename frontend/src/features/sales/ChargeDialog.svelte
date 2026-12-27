<script lang="ts">
  import { tick } from 'svelte'
  import { PaymentMethodCash, PaymentMethodTransfer, type Payment, type PaymentMethod } from '$contract'
  import { roundCash, TransferPanel } from '$features/payments'
  import { formatMoney, MAX_CENTS, parseCents } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'

  type Props = {
    totalCents: number
    /** What cash is rounded to. */
    cashStepCents: number
    /** What the customers transfer to, or empty. */
    transferAlias: string
    /** Saves the sale. If it fails, the dialog stays open and says why. */
    onpay: (payment: Payment) => Promise<void>
    onclose: () => void
  }

  let { totalCents, cashStepCents, transferAlias, onpay, onclose }: Props = $props()

  const t = $derived(i18n.t.sales)
  const formId = $props.id()

  let dialog: Dialog
  let receivedField = $state<TextField>()
  let method = $state<PaymentMethod>(PaymentMethodCash)
  let receivedText = $state('')
  let submitted = $state(false)
  let isOpen = $state(false)
  let error = $state.raw<unknown>()
  let paying: Promise<void> | undefined

  const isCash = $derived(method === PaymentMethodCash)
  const amountCents = $derived(isCash ? roundCash(totalCents, cashStepCents) : totalCents)
  // Null if the customer pays the exact amount, and undefined if it is not a number.
  const received = $derived(isCash ? parseCents(receivedText) : null)
  const changeCents = $derived(received == null ? undefined : received - amountCents)
  const receivedError = $derived.by(() => {
    if (received === undefined) return i18n.t.common.invalidNumber
    if (received !== null && received > MAX_CENTS) return i18n.t.common.tooLarge
    return changeCents !== undefined && changeCents < 0 ? t.notEnough : undefined
  })

  export async function open() {
    method = PaymentMethodCash
    receivedText = ''
    submitted = false
    error = undefined
    isOpen = true
    dialog.open()
    await tick()
    receivedField?.focus()
  }

  /**
   * Closes it to go on with the sale, and returns whether it did. If it is being paid, it waits
   * until it is, and stays open if that fails.
   */
  export async function leave(): Promise<boolean> {
    try {
      await paying
    } catch {
      return false
    }
    dialog.close()
    return true
  }

  function accept(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (receivedError || received === undefined) return
    void pay({ method, amountCents, receivedCents: received, transferId: null })
  }

  async function pay(payment: Payment) {
    if (paying) return
    error = undefined
    paying = onpay(payment)
    try {
      await paying
      // The event of closing it comes later, and nobody waits for a transfer any more.
      isOpen = false
      await tick()
      dialog.close()
    } catch (cause) {
      error = cause
    } finally {
      paying = undefined
    }
  }
</script>

{#snippet row(label: string, amount: string)}
  <div class="flex justify-between gap-4 text-ink-muted">
    <dt>{label}</dt>
    <dd class="shrink-0">{amount}</dd>
  </div>
{/snippet}

<Dialog
  bind:this={dialog}
  title={t.charge}
  onclose={() => {
    isOpen = false
    onclose()
  }}
>
  <form id={formId} onsubmit={accept} class="mt-2 flex flex-col gap-4" {@attach moveInForm(i18n.t.keyboard.move)}>
    <dl class="tabular-nums">
      {#if amountCents !== totalCents}
        {@render row(t.total, formatMoney(totalCents))}
        {@render row(t.rounding, `− ${formatMoney(totalCents - amountCents)}`)}
      {/if}
      <div class="flex items-baseline justify-between gap-4">
        <dt class="font-semibold">{t.toCharge}</dt>
        <dd class="shrink-0 text-4xl font-bold">{formatMoney(amountCents)}</dd>
      </div>
    </dl>
    <Choice
      label={t.method}
      quickLabel={t.otherMethod}
      options={[
        { value: PaymentMethodCash, label: i18n.t.payments.methods.cash, digit: '7' },
        { value: PaymentMethodTransfer, label: i18n.t.payments.methods.transfer, digit: '9' },
      ]}
      bind:value={method}
    />
    {#if isCash}
      <div class="grid grid-cols-2 gap-4">
        <TextField
          bind:this={receivedField}
          digit="5"
          label={t.received}
          prefix="$"
          numeric
          focused
          bind:value={receivedText}
          error={submitted ? receivedError : undefined}
        />
        {#if changeCents === undefined}
          <p class="text-sm text-ink-muted">{t.receivedHint}</p>
        {:else}
          <p class={['flex flex-col gap-1 tabular-nums', changeCents < 0 ? 'text-ink-muted' : 'text-accent']}>
            <span class="font-semibold">{changeCents < 0 ? t.missing : t.change}</span>
            <output class="text-3xl font-bold wrap-anywhere">{formatMoney(Math.abs(changeCents))}</output>
          </p>
        {/if}
      </div>
    {:else if isOpen}
      <TransferPanel
        {amountCents}
        alias={transferAlias}
        onpaid={({ id }) => pay({ method, amountCents, receivedCents: null, transferId: id })}
      />
    {/if}
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary digit="3" submits={formId} label={t.charge} />
  {/snippet}
</Dialog>
