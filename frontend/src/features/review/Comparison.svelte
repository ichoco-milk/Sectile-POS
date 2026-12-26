<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { SideAuthor } from '$contract'
  import { network } from '$features/devices'
  import { ApiError } from '$shared/api/client'
  import { formatAgo, formatMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst, moveInForm } from '$shared/keyboard/arrows'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'

  type Props = {
    title: string
    /** What happened, and what the user can do. */
    text: string
    imageUrl?: string | null
    sides: SideAuthor[]
    nameOf?: (deviceId: string) => string
    saveLabel: string
    /** Chooses all that a side says. Without it there is nothing to choose. */
    onchooseall?: (side: number) => void
    /** Saves what was chosen. It returns false if something is still to be chosen. */
    onsave: () => Promise<boolean>
    /** Runs once it is decided, here or in another PC. */
    ondecided: (isElsewhere: boolean) => void
    /** What each side says of each field. */
    rows: Snippet
    /** The other things that can be decided. Each one gets what runs it. */
    actions?: Snippet<[decide: (action: () => Promise<boolean>) => Promise<void>]>
  }

  let {
    title,
    text,
    imageUrl,
    sides,
    nameOf = network.nameOf,
    saveLabel,
    onchooseall,
    onsave,
    ondecided,
    rows,
    actions,
  }: Props = $props()

  const t = $derived(i18n.t.review)
  const formId = $props.id()

  let form: HTMLFormElement
  let isDeciding = false
  let error = $state<unknown>()

  async function decide(action: () => Promise<boolean>) {
    if (isDeciding) return
    isDeciding = true
    error = undefined
    try {
      if (await action()) {
        ondecided(false)
        return
      }
      await focusFirstError(form)
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === 'already_settled') ondecided(true)
      else error = cause
    } finally {
      isDeciding = false
    }
  }

  function onsubmit(event: SubmitEvent) {
    event.preventDefault()
    void decide(onsave)
  }
</script>

<form
  bind:this={form}
  id={formId}
  {onsubmit}
  class="flex min-h-0 flex-1 flex-col gap-4"
  {@attach moveInForm(i18n.t.keyboard.move)}
  {@attach focusFirst}
>
  <!-- The room around is for the focus of what is at the edges, which would be cut. -->
  <div class="-m-2 flex min-h-0 flex-1 flex-col gap-4 overflow-auto p-2">
    <div class="flex items-center gap-4">
      {#if imageUrl}
        <img src={imageUrl} alt="" class="size-16 shrink-0 rounded-lg object-cover" draggable="false" />
      {/if}
      <div class="min-w-0">
        <h2 class="text-lg font-bold wrap-anywhere">{title}</h2>
        <p class="max-w-3xl text-ink-muted">{text}</p>
      </div>
    </div>
    <div
      class="grid max-w-5xl gap-x-3 gap-y-4"
      style:grid-template-columns="6rem repeat({sides.length}, minmax(10rem, 1fr))"
    >
      {#each sides as side, index (index)}
        <div class={['flex flex-col items-center gap-1.5 text-center', index === 0 && 'col-start-2']}>
          <span title={formatMoment(side.saidAt)}>
            <span class="font-semibold wrap-anywhere">{nameOf(side.deviceId)},</span>
            <span class="text-ink-muted">{formatAgo(side.saidAt)}</span>
          </span>
          {#if onchooseall}
            <Button
              digit={index < 9 ? (String(index + 1) as PlaceDigit) : undefined}
              label={t.chooseAll}
              onclick={() => onchooseall(index)}
            />
          {/if}
        </div>
      {/each}
      {@render rows()}
    </div>
  </div>
  {#if error}<ErrorMessage {error} />{/if}
  <div class="flex flex-wrap gap-3">
    <Button primary submits={formId} label={saveLabel} />
    {@render actions?.(decide)}
  </div>
</form>
