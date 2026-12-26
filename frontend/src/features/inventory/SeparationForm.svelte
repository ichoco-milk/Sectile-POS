<script lang="ts">
  import { Boxes, ImageOff } from '@lucide/svelte'
  import { untrack } from 'svelte'
  import type { Product, Separation } from '$contract'
  import { network } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { focusFirst, moveInForm } from '$shared/keyboard/arrows'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { formatMoney } from '$shared/money'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { separateProduct } from './api'
  import { calculateQuantity } from './quantity'

  type Props = {
    id: string
    revision: string
    /** At least one, with the most likely one first. */
    separations: Separation[]
  }

  let { id, revision, separations }: Props = $props()

  const t = $derived(i18n.t.inventory)
  const formId = $props.id()

  let recordId = $state(untrack(() => separations[0].recordId))
  const separation = $derived(separations.find((separation) => separation.recordId === recordId)!)

  let keptText = $state('')
  let separatedText = $state('')
  const kept = $derived(calculateQuantity(keptText, 0, 0))
  const separated = $derived(calculateQuantity(separatedText, 0, 0))

  let submitted = $state(false)
  let isSaving = false
  let error = $state<unknown>()

  const errorOf = (quantity: ReturnType<typeof calculateQuantity>) =>
    submitted && typeof quantity === 'string' ? t.quantityErrors[quantity] : undefined

  async function save(event: SubmitEvent & { currentTarget: HTMLFormElement }) {
    event.preventDefault()
    submitted = true
    if (typeof kept === 'string' || typeof separated === 'string') return focusFirstError(event.currentTarget)
    if (isSaving) return
    isSaving = true
    error = undefined
    try {
      const product = await separateProduct(id, {
        revision,
        recordId,
        keptQuantity: kept,
        separatedQuantity: separated,
      })
      // The newest one is the first of all.
      location.hash = hrefTo(paths.inventory, { page: 1, product })
    } catch (cause) {
      error = cause
    } finally {
      isSaving = false
    }
  }
</script>

{#snippet summary(product: Product)}
  <div class="flex items-center gap-4">
    <span class="flex size-24 shrink-0 items-center justify-center rounded-lg bg-canvas text-ink-muted">
      {#if product.imageUrl}
        <img src={product.imageUrl} alt="" class="size-full rounded-lg object-cover" draggable="false" />
      {:else}
        <ImageOff size={28} strokeWidth={1.5} aria-hidden="true" />
      {/if}
    </span>
    <div class="min-w-0">
      <h2 class="text-lg font-bold wrap-anywhere">{product.name}</h2>
      <p class="text-ink-muted wrap-anywhere">{product.barcode || i18n.t.review.withoutBarcode}</p>
      <p class="font-semibold tabular-nums">
        {product.priceCents === null ? t.withoutPrice : formatMoney(product.priceCents)}
      </p>
    </div>
  </div>
{/snippet}

<form
  id={formId}
  onsubmit={save}
  class="flex max-w-4xl flex-col gap-5"
  {@attach moveInForm(i18n.t.keyboard.move)}
  {@attach focusFirst}
>
  <p class="max-w-3xl">{t.separateText(t.units(separation.kept.quantity))}</p>
  {#if separations.length > 2}
    <Choice
      label={t.whichIsOther}
      options={separations.map(({ recordId, separated }, index) => ({
        value: recordId,
        label: separated.name,
        digit: index < 6 ? (String(index + 4) as PlaceDigit) : undefined,
      }))}
      bind:value={recordId}
    />
  {/if}
  <div class="grid grid-cols-2 gap-4">
    <div class="flex flex-col gap-4 rounded-xl bg-surface p-4 shadow-card">
      {@render summary(separation.kept)}
      <TextField label={t.quantity} digit="1" Icon={Boxes} numeric bind:value={keptText} error={errorOf(kept)} />
    </div>
    <div class="flex flex-col gap-4 rounded-xl bg-surface p-4 shadow-card">
      {@render summary(separation.separated)}
      <TextField label={t.quantity} digit="2" Icon={Boxes} numeric bind:value={separatedText} error={errorOf(separated)} />
    </div>
  </div>
  {#if network.missing}
    <p role="status">{i18n.t.devices.missing.count(network.missing.names, network.missing.count)}</p>
  {/if}
  {#if error}<ErrorMessage {error} />{/if}
  <div><Button primary digit="3" submits={formId} label={t.separate} /></div>
</form>
