<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { MergeResponse, MergeResult } from '$contract'
  import { cancelPairing, network } from '$features/devices'
  import { VariableComparison } from '$features/review'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst, moveFocus } from '$shared/keyboard/arrows'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getMerge } from './api'
  import MergeForm from './MergeForm.svelte'

  const t = $derived(i18n.t.merge)

  let merge = $state.raw<MergeResponse>()
  let result = $state.raw<MergeResult>()
  /** After it, the user has to ask for another code. */
  let error = $state.raw<unknown>()

  const hasVariables = $derived(merge !== undefined && merge.variables.length > 0)

  async function compare() {
    try {
      merge = await getMerge()
    } catch (cause) {
      error = cause
    }
  }
  void compare()

  // Leaving is not wanting to go on. It does nothing once they are linked.
  onDestroy(() => void cancelPairing().catch(() => {}))

  function onmerged(merged: MergeResult) {
    result = merged
    void network.refresh()
  }

  function nameOf(id: string) {
    const known = network.current?.devices.find((device) => device.id === id)
    if (known?.isThis) return i18n.t.devices.thisDevice
    // Those that this PC does not know are the other one, or some of its network.
    return known?.name ?? merge!.deviceName
  }
</script>

<Screen
  isForm
  hasOwnScroll={hasVariables}
  title={merge ? t.title(merge.deviceName) : t.titleWithoutName}
  backHref={hrefTo(paths.devices)}
>
  <main class="flex min-h-0 flex-1 flex-col gap-4">
    {#if error}
      <ErrorMessage {error} />
      <div {@attach focusFirst}><Button primary isDefault label={t.goToDevices} href={hrefTo(paths.devices)} /></div>
    {:else if !merge}
      <p role="status" class="text-ink-muted">{t.comparing}</p>
    {:else if result}
      <div role="status" class="flex flex-col gap-1 text-lg">
        <p class="font-semibold">{t.done(merge.deviceName)}</p>
        {#if result.toReview > 0}<p>{t.toReview(result.toReview)}</p>{/if}
      </div>
      <div class="flex flex-wrap gap-3" {@attach moveFocus('move', i18n.t.keyboard.move)} {@attach focusFirst}>
        {#if result.toReview > 0}
          <Button primary isDefault label={t.review} href={hrefTo(paths.review)} />
        {/if}
        <Button
          primary={result.toReview === 0}
          isDefault={result.toReview === 0}
          label={t.goToDevices}
          href={hrefTo(paths.devices)}
        />
      </div>
    {:else if hasVariables}
      <p class="text-ink-muted">{t.variables(merge.variables.length)}</p>
      {#key merge}
        <VariableComparison
          conflict={merge.variables[0]}
          path="/api/network/merge/variables"
          {nameOf}
          ondecided={compare}
        />
      {/key}
    {:else}
      <MergeForm {merge} {onmerged} onfailed={(cause) => (error = cause)} />
    {/if}
  </main>
</Screen>
