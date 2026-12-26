<script lang="ts">
  import { untrack } from 'svelte'
  import type { VariableConflict } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { joinVariables, renameVariable, settleVariable, type VariablesPath } from './api'
  import { chooseDefaults, chooseSide, optionsOf } from './choices'
  import Comparison from './Comparison.svelte'
  import ComparisonRow from './ComparisonRow.svelte'

  type Props = {
    /** Another conflict is another component. */
    conflict: VariableConflict
    path?: VariablesPath
    /** The name of a PC. Without it, only those of the network have one. */
    nameOf?: (deviceId: string) => string
    ondecided: (isElsewhere: boolean) => void
  }

  const FIELDS = ['isDeleted', 'name', 'definition'] as const

  let { conflict, path = '/api/variables', nameOf, ondecided }: Props = $props()

  const t = $derived(i18n.t.review)
  const {
    variables: [variable, other],
    revision,
    sides,
  } = untrack(() => conflict)

  let chosen = $state(chooseDefaults(FIELDS, sides))
  let submitted = $state(false)

  const isDeleting = $derived(chosen.isDeleted !== undefined && sides[chosen.isDeleted].isDeleted!.value)
  const mustChoose = other !== undefined && sides[0].definition !== null
  const definitionError = $derived(submitted && mustChoose && chosen.definition === undefined ? t.chooseValue : undefined)
  const productCount = variable.productCount + (other?.productCount ?? 0)

  async function save(): Promise<boolean> {
    submitted = true
    if (definitionError) return false
    if (other) {
      const [kept, joined] = chosen.definition === 1 ? [other, variable] : [variable, other]
      await joinVariables(path, kept.id, { otherId: joined.id, revision })
      return true
    }
    const versionOf = (field: 'name' | 'definition') =>
      chosen[field] === undefined ? null : sides[chosen[field]][field]!.version
    await settleVariable(path, variable.id, {
      revision,
      name: versionOf('name'),
      definition: versionOf('definition'),
      isDeleted: chosen.isDeleted === undefined ? null : isDeleting,
    })
    return true
  }

  const text = $derived.by(() => {
    const parts: string[] = []
    if (other) parts.push(t.sameVariableName(variable.name, other.name))
    else parts.push(sides.some(({ isDeleted }) => isDeleted) ? t.deletedInOne : t.changed)
    if (productCount > 0) parts.push(i18n.t.variables.changesPrices(productCount))
    return parts.join(' ')
  })

  /** The second one already shows a name of its own, which it gets to keep. */
  async function distinguish(): Promise<boolean> {
    await renameVariable(path, other.id, other.revision, other.name)
    return true
  }
</script>

<Comparison
  title={other ? t.isSameVariable : variable.name}
  {text}
  {sides}
  {nameOf}
  saveLabel={other ? t.itIsTheSameVariable : i18n.t.common.save}
  onchooseall={!other || mustChoose ? (side) => chooseSide(chosen, FIELDS, sides, side) : undefined}
  onsave={save}
  {ondecided}
>
  {#snippet rows()}
    <ComparisonRow label={t.variable} options={optionsOf(sides, 'isDeleted')} bind:chosen={chosen.isDeleted}>
      {#snippet option(isDeleted)}{isDeleted ? t.deleteIt : t.keepIt}{/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.variables.name}
      options={optionsOf(sides, 'name')}
      bind:chosen={chosen.name}
      disabled={isDeleting}
    >
      {#snippet option(name)}{name}{/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.variables.value}
      options={optionsOf(sides, 'definition')}
      bind:chosen={chosen.definition}
      error={definitionError}
      disabled={isDeleting}
    >
      {#snippet option({ formula, isTax })}
        <span class="font-semibold">{formula}</span>
        <span class="text-sm text-ink-muted">{isTax ? t.isTax : t.isNotTax}</span>
      {/snippet}
    </ComparisonRow>
  {/snippet}
  {#snippet actions(decide)}
    {#if other}
      <Button digit="3" label={t.areDistinctVariables} onclick={() => decide(distinguish)} />
    {/if}
  {/snippet}
</Comparison>
