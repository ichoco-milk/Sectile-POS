<script lang="ts">
  import type { MergeAnswer, MergeResponse, MergeResult } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst, moveInForm } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import { merge as mergeBoth } from './api'

  type Props = {
    merge: MergeResponse
    onmerged: (result: MergeResult) => void
    onfailed: (cause: unknown) => void
  }

  let { merge, onmerged, onfailed }: Props = $props()

  const t = $derived(i18n.t.merge)
  const formId = $props.id()

  let details = $state<MergeAnswer>('neither')
  let units = $state<MergeAnswer | ''>('')
  let submitted = $state(false)
  let isLinking = $state(false)
  let form: HTMLFormElement

  const lines = $derived(
    [
      { count: merge.same, text: t.same(merge.same) },
      { count: merge.different, text: t.different(merge.different) },
      { count: merge.doubtful, text: t.doubtful(merge.doubtful) },
      { count: merge.onlyThere, text: t.onlyThere(merge.onlyThere, merge.deviceName) },
      { count: merge.onlyHere, text: t.onlyHere(merge.onlyHere) },
    ].filter(({ count }) => count > 0),
  )
  // Those that are left for later are asked about their units one by one.
  const asksUnits = $derived(merge.hasUnitsInBoth && (merge.same > 0 || details !== 'neither'))
  const isMissing = $derived(asksUnits && units === '')

  async function link(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (isMissing) return focusFirstError(form)
    if (isLinking) return
    isLinking = true
    try {
      onmerged(await mergeBoth({ details, units: units || 'neither' }))
    } catch (cause) {
      onfailed(cause)
    }
  }
</script>

<form
  bind:this={form}
  id={formId}
  onsubmit={link}
  class="flex max-w-3xl flex-col gap-5"
  {@attach moveInForm(i18n.t.keyboard.move)}
  {@attach focusFirst}
>
  <p class="text-ink-muted">{t.intro}</p>
  <ul class="flex flex-col gap-1.5 rounded-xl bg-surface p-5 shadow-card">
    {#each lines as { text } (text)}<li>{text}</li>{:else}<li>{t.nothing}</li>{/each}
  </ul>
  {#if merge.different > 0}
    <Choice
      label={t.details}
      options={[
        { value: 'neither', label: t.reviewLater },
        { value: 'here', label: t.detailsHere },
        { value: 'there', label: t.detailsThere(merge.deviceName) },
      ]}
      bind:value={details}
    />
  {/if}
  {#if asksUnits}
    <Choice
      label={t.units}
      options={[
        { value: 'neither', label: t.add },
        { value: 'here', label: t.unitsHere },
        { value: 'there', label: t.unitsThere(merge.deviceName) },
      ]}
      bind:value={units}
      hint={t.unitsHelp}
      error={submitted && isMissing ? t.chooseUnits : undefined}
    />
  {/if}
  {#if isLinking}
    <p role="status" class="font-semibold">{t.linking}</p>
  {:else}
    <div class="flex flex-wrap gap-3">
      <Button primary submits={formId} label={t.link} />
      <Button label={i18n.t.common.cancel} href={hrefTo(paths.devices)} />
    </div>
  {/if}
</form>
