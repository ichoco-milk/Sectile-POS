<script lang="ts">
  import { flushSync } from 'svelte'
  import type { FormulaAnalysis, Variable, VariableInput } from '$contract'
  import { network } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import { clickShortcut } from '$shared/keyboard/shortcuts'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import KeyBadge from '$shared/ui/KeyBadge.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { analyzeVariable, saveVariable } from './api'
  import FormulaField from './FormulaField.svelte'

  type Props = {
    variables: Variable[]
    onsaved: (id: string) => void
  }

  let { variables, onsaved }: Props = $props()

  const t = $derived(i18n.t.variables)
  const formId = $props.id()
  const NAME = /^[\p{L}_][\p{L}\p{N}\p{M}_]*$/u

  let dialog: Dialog
  let edited = $state.raw<Variable>()
  let name = $state('')
  let formula = $state('')
  let isTax = $state(false)
  let analysis = $state.raw<FormulaAnalysis>()
  let submitted = $state(false)
  let saving = false
  let error = $state<unknown>()
  // Makes the fields again each time it opens, as if nobody had touched them.
  let opened = $state(0)

  const nameError = $derived.by(() => {
    if (!name) return i18n.t.common.required
    return NAME.test(name) ? undefined : t.invalidName
  })

  /** Opens it to edit a variable or, without one, to create it. */
  export function open(variable?: Variable) {
    edited = variable
    name = variable?.name ?? ''
    formula = variable?.formula ?? ''
    isTax = variable?.isTax ?? false
    analysis = undefined
    submitted = false
    error = undefined
    opened++
    // The dialog gives the focus to its first field, which has to be the new one.
    flushSync()
    dialog.open()
  }

  async function save(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
    event.preventDefault()
    const form = event.currentTarget
    submitted = true
    if (saving) return
    saving = true
    error = undefined
    // While it waits the user may go on writing, and they did not accept that.
    const isSameDefinition = edited?.formula === formula && edited.isTax === isTax
    const input: VariableInput = {
      revision: edited?.revision ?? '',
      name: edited?.name === name ? null : name,
      definition: isSameDefinition ? null : { formula, isTax },
    }
    const accepted = nameError ? undefined : input
    try {
      // The last analysis may be of the text before the last key.
      analysis = await analyzeVariable(formula, edited?.id)
      if (!accepted || analysis.error) return await focusFirstError(form)
      const id = await saveVariable(edited?.id, accepted)
      dialog.close()
      onsaved(id)
    } catch (cause) {
      error = cause
    } finally {
      saving = false
    }
  }
</script>

<Dialog bind:this={dialog} title={edited ? t.edit : t.add}>
  <form id={formId} onsubmit={save} class="mt-4 flex flex-col gap-4" {@attach moveInForm(i18n.t.keyboard.move)}>
    {#key opened}
      <!-- A name is a single word in capitals, so a space becomes what joins two. -->
      <TextField
        label={t.name}
        digit="8"
        bind:value={() => name, (written) => (name = written.replace(/\s/g, '_').toUpperCase())}
        maxlength={50}
        error={submitted ? nameError : undefined}
      />
      <FormulaField
        label={t.value}
        digit="5"
        bind:value={formula}
        bind:analysis
        variables={variables.filter(({ id }) => id !== edited?.id)}
        analyze={(text) => analyzeVariable(text, edited?.id)}
        hint={t.formulaHint}
        showsError={submitted}
      />
    {/key}
    <label class="flex items-center gap-2 font-semibold">
      <KeyBadge keys={['2']} />
      <input
        type="checkbox"
        class="size-5 accent-primary"
        bind:checked={isTax}
        {@attach clickShortcut(['2'], t.isTax)}
      />
      {t.isTax}
    </label>
    {#if analysis && analysis.expanded !== analysis.tokens.map(({ text }) => text).join('')}
      <p class="wrap-anywhere">= {analysis.expanded}</p>
    {/if}
    {#if edited && edited.productCount > 0}
      <p class="text-ink-muted">{t.changesPrices(edited.productCount)}</p>
    {/if}
    {#if edited && network.missing}
      <p class="text-ink-muted">{i18n.t.devices.missing.variable(network.missing.names, network.missing.count)}</p>
    {/if}
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  {#snippet actions()}
    <span class="mr-auto self-center text-sm text-ink-muted">{i18n.t.keyboard.placesHint}</span>
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary digit="3" submits={formId} label={i18n.t.common.save} />
  {/snippet}
</Dialog>
