<script lang="ts">
  import { ExternalLink } from '@lucide/svelte'
  import type { PaymentAccount, Transfer } from '$contract'
  import { openPage } from '$shared/appWindow'
  import { formatMoment } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { connectPayments, disconnectPayments, getPaymentAccount, getRecentTransfers } from './api'

  /** Where the owner of an account makes its token. */
  const TOKENS_PAGE = 'https://www.mercadopago.com.ar/developers/panel/app'
  const MAX_TOKEN_CHARS = 300

  /** The form that it is in, which has to call `connect` when it is submitted. */
  let { formId }: { formId: string } = $props()

  const t = $derived(i18n.t.payments.account)

  let account = $state.raw<PaymentAccount>()
  let token = $state('')
  let transfers = $state.raw<Transfer[]>()
  let error = $state.raw<unknown>()
  let isBusy = $state(false)
  let tokenField = $state<TextField>()
  let disconnectDialog: ConfirmDialog

  async function run(action: () => Promise<void>) {
    if (isBusy) return
    isBusy = true
    error = undefined
    try {
      await action()
    } catch (cause) {
      error = cause
    } finally {
      isBusy = false
    }
  }

  const load = () =>
    run(async () => {
      account = await getPaymentAccount()
    })
  void load()

  export function connect() {
    if (account?.isConnected) return
    if (token.trim() === '') {
      tokenField?.focus()
      return
    }
    void run(async () => {
      account = await connectPayments(token)
      token = ''
      transfers = undefined
    })
  }

  const look = () =>
    run(async () => {
      transfers = undefined
      transfers = await getRecentTransfers()
    })
</script>

{#snippet step(number: number, text: string)}
  <p class="flex gap-3">
    <span class="w-4 shrink-0 font-bold text-accent">{number}.</span>
    <span>{text}</span>
  </p>
{/snippet}

<section class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card">
  <h2 class="text-lg font-bold">{t.title}</h2>
  <p class="text-ink-muted">{t.explanation}</p>
  {#if account?.isConnected}
    <p role="status" class="font-semibold text-accent">{t.connected(account.name)}</p>
    <p>{t.tryIt}</p>
    <div class="flex flex-wrap gap-3">
      <Button digit="7" label={t.look} onclick={look} />
      <Button danger digit="8" label={t.disconnect} onclick={() => disconnectDialog.open()} />
    </div>
    {#if isBusy}
      <p class="text-ink-muted">{t.looking}</p>
    {:else if transfers?.length === 0}
      <p role="status">{t.none}</p>
    {:else if transfers}
      <ul aria-label={t.recent} class="flex flex-col gap-1 tabular-nums">
        {#each transfers as { id, amountCents, arrivedAt } (id)}
          <li class="flex justify-between gap-4">
            <span>{formatMoment(arrivedAt)}</span>
            <span class="font-semibold">{formatMoney(amountCents)}</span>
          </li>
        {/each}
      </ul>
    {/if}
  {:else if account}
    {@render step(1, t.steps.create)}
    <div class="pl-7"><Button digit="7" Icon={ExternalLink} label={t.openPage} onclick={() => openPage(TOKENS_PAGE)} /></div>
    {@render step(2, t.steps.activate)}
    {@render step(3, t.steps.paste)}
    <div class="flex flex-col gap-4 pl-7">
      <TextField bind:this={tokenField} digit="6" label={t.token} maxlength={MAX_TOKEN_CHARS} bind:value={token} />
      <p class="text-sm text-ink-muted">{t.secret}</p>
      <div class="flex items-center gap-4">
        <Button primary submits={formId} label={t.connect} />
        <span role="status" class="text-ink-muted">{isBusy ? t.connecting : ''}</span>
      </div>
    </div>
  {/if}
  {#if error}<ErrorMessage {error} onretry={account ? undefined : load} />{/if}
</section>

<ConfirmDialog
  bind:this={disconnectDialog}
  question={t.disconnectQuestion}
  warning={t.disconnectWarning}
  confirmLabel={t.disconnect}
  action={disconnectPayments}
  onsuccess={() => {
    transfers = undefined
    void load()
  }}
/>
