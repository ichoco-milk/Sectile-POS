<script lang="ts">
  import { Banknote, Landmark } from '@lucide/svelte'
  import { onArrival } from '$features/devices'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Choice from '$shared/ui/Choice.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import AccountCard from './AccountCard.svelte'
  import { isAlias } from './alias'
  import { getPaymentSettings, savePaymentSettings } from './api'
  import { roundCash } from './rounding'

  /** Those of internal/payments/payments.go. The first one does not round. */
  const CASH_STEPS = [1, 1_000, 5_000, 10_000]
  /** A total that each step rounds to another amount. */
  const EXAMPLE_CENTS = 128_765

  const t = $derived(i18n.t.payments)
  const formId = $props.id()

  // A choice is between texts.
  let step = $state('')
  let alias = $state('')
  let isAliasWrong = $state(false)
  let error = $state.raw<unknown>()

  let savedAlias = ''
  let aliasField = $state<TextField>()
  let accountCard: AccountCard

  async function load() {
    try {
      const settings = await getPaymentSettings()
      step = String(settings.cashStepCents)
      savedAlias = settings.transferAlias
      // What is being written stays.
      if (!aliasField?.hasFocus()) alias = savedAlias
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()
  onArrival(load)

  async function save() {
    try {
      await savePaymentSettings({ cashStepCents: Number(step), transferAlias: savedAlias })
      error = undefined
    } catch (cause) {
      // Shows again what is really saved.
      await load()
      error = cause
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    // The rest is saved with each change, and leaving a field with Enter is one.
    if (!aliasField?.hasFocus()) accountCard.connect()
  }

  async function saveAlias() {
    const written = alias.trim()
    isAliasWrong = written !== '' && !isAlias(written)
    if (isAliasWrong) return
    try {
      await savePaymentSettings({ cashStepCents: Number(step), transferAlias: written })
      savedAlias = written
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
</script>

<Screen isForm title={t.title} backHref={hrefTo(paths.home)}>
  <main>
    <form
      id={formId}
      onsubmit={submit}
      class="flex max-w-3xl flex-col gap-5"
      {@attach moveInForm(i18n.t.keyboard.move)}
    >
      {#if error}<ErrorMessage {error} onretry={load} />{/if}
      <section class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card">
        <h2 class="flex items-center gap-3 text-lg font-bold">
          <Banknote size={24} class="text-accent" aria-hidden="true" />
          {t.methods.cash}
        </h2>
        <p class="text-ink-muted">{t.cashExplanation}</p>
        {#if step}
          <Choice
            label={t.rounding}
            options={CASH_STEPS.map((cents, index) => ({
              value: String(cents),
              label: cents === 1 ? t.noRounding : formatMoney(cents),
              digit: String(index + 1) as PlaceDigit,
            }))}
            bind:value={step}
            onchange={save}
          />
          <p role="status">
            {t.roundingExample(formatMoney(EXAMPLE_CENTS), formatMoney(roundCash(EXAMPLE_CENTS, Number(step))))}
          </p>
        {/if}
      </section>
      <section class="flex flex-col gap-4 rounded-xl bg-surface p-5 shadow-card">
        <h2 class="flex items-center gap-3 text-lg font-bold">
          <Landmark size={24} class="text-accent" aria-hidden="true" />
          {t.methods.transfer}
        </h2>
        <p class="text-ink-muted">{t.transferExplanation}</p>
        {#if step}
          <div class="max-w-80">
            <TextField
              bind:this={aliasField}
              digit="5"
              label={t.alias}
              hint={t.aliasHint}
              maxlength={22}
              bind:value={alias}
              error={isAliasWrong ? t.invalidAlias : undefined}
              onchange={saveAlias}
            />
          </div>
        {/if}
      </section>
      <AccountCard bind:this={accountCard} {formId} />
    </form>
  </main>
</Screen>
