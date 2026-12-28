<script lang="ts">
  import { Search, Tag } from '@lucide/svelte'
  import { untrack } from 'svelte'
  import {
    QuantityChangeKindCount,
    type FormulaAnalysis,
    type PendingProduct,
    type ProductInput,
    type ProductToChange,
    type QuantityChange,
    type Variable,
  } from '$contract'
  import { network } from '$features/devices'
  import { FormulaField } from '$features/variables'
  import { formatForField, MAX_CENTS, parseCents } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { addPendingProduct, analyzePrice, saveProduct } from './api'
  import BarcodeField from './BarcodeField.svelte'
  import type { Match } from './barcodeSearch.svelte'
  import { base64Of } from './photo'
  import PhotoField from './PhotoField.svelte'
  import PriceBreakdown from './PriceBreakdown.svelte'
  import PriceSearchDialog from './PriceSearchDialog.svelte'
  import QuantityField from './QuantityField.svelte'

  type Props = {
    /** The product to edit. Without one, it creates it. */
    product?: ProductToChange
    /** What was sold without being in the inventory, if this is to add it. */
    pending?: PendingProduct
    /** The barcode that a new product starts with. */
    initialBarcode: string
    /** The formula that the price starts with. */
    initialFormula: string
    variables: Variable[]
    /** Whether a sale waits for the product, so that Enter saves from any field. */
    isUrgent?: boolean
    /** Whether leaving would lose something that the user wrote. */
    hasChanges: boolean
    onsaved: (id: string, name: string) => void
  }

  let { product, pending, initialBarcode, initialFormula, variables, isUrgent = false, hasChanges = $bindable(), onsaved }: Props = $props()

  const t = $derived(i18n.t.inventory)
  const formId = $props.id()
  /** The one that a new product gets. If the answer to saving does not arrive, saving again does not make another one. */
  const newId = crypto.randomUUID()

  // The fields start from the product, and are the user's from then on.
  const initial = untrack(() => product)
  let barcode = $state(initial?.barcode ?? untrack(() => initialBarcode))
  const initialName = initial?.name ?? untrack(() => pending?.name) ?? ''
  let name = $state(initialName)
  let costText = $state(formatForField(initial?.costCents ?? null))
  let formula = $state(untrack(() => initialFormula))
  let quantity = $state.raw<QuantityChange | null | undefined>(null)
  let photo = $state(initial?.imageUrl ?? null)

  let form: HTMLFormElement
  let nameField: TextField
  let costField: TextField
  let quantityField: QuantityField
  let priceDialog: PriceSearchDialog

  // What the last barcode filled in. It is the user's as soon as they change it.
  let filled = $state.raw<{ name: string; photo: string | null }>({ name: '', photo: null })

  let analysis = $state.raw<FormulaAnalysis>()
  let submitted = $state(false)
  let saving = false
  let saveError = $state<unknown>()

  // Undefined if what is written is not a number.
  const cost = $derived(parseCents(costText))
  const nameError = $derived(name.trim() ? undefined : i18n.t.common.required)
  const costError = $derived.by(() => {
    if (cost === undefined) return i18n.t.common.invalidNumber
    if (cost !== null && cost > MAX_CENTS) return i18n.t.common.tooLarge
    return analysis?.error?.code === 'needs_cost' ? i18n.t.common.required : undefined
  })

  const isPriceChanged = $derived(costText !== formatForField(initial?.costCents ?? null) || formula !== initialFormula)

  // What a barcode brings is one scan away, so it is not the user's work.
  $effect(() => {
    hasChanges =
      (name !== initialName && name !== filled.name) ||
      (photo !== (initial?.imageUrl ?? null) && photo !== filled.photo) ||
      (initial !== undefined && barcode !== initial.barcode) ||
      isPriceChanged ||
      quantity !== null
  })

  /** Takes back what the last barcode filled in, which was of another product. */
  function clearMatch() {
    if (name === filled.name) name = ''
    if (photo === filled.photo) photo = initial?.imageUrl ?? null
  }

  /** Fills in what is still empty. */
  function fillMatch(match: Match) {
    filled = { name: name.trim() ? '' : match.name, photo: photo ? null : match.photo }
    if (filled.name) {
      name = filled.name
      // The cost is what is left to write.
      if (nameField.hasFocus()) costField.focus()
    }
    if (filled.photo) photo = filled.photo
  }

  // A new product has the quantity after the cost, and one that is there changes only one thing most times.
  const goesOn = $derived(!product && !isUrgent)

  function acceptCost() {
    // Saving says what is wrong, as when a barcode was scanned there.
    if (cost === undefined || (cost !== null && cost > MAX_CENTS)) form.requestSubmit()
    else quantityField.focus()
  }

  /** What the user did. It leaves out what they did not touch, which another PC may be changing. */
  function changesTo(costCents: number | null, quantity: QuantityChange | null): ProductInput {
    // A product from before there were prices has none, although the form offers one.
    const hasPrice = Boolean(initial?.formula)
    return {
      id: product || pending ? undefined : newId,
      revision: initial?.revision ?? '',
      name: name === initial?.name ? null : name,
      barcode: barcode === initial?.barcode ? null : barcode,
      price: hasPrice && !isPriceChanged ? null : { costCents, formula },
      quantity,
      image: photo !== null && photo !== initial?.imageUrl ? base64Of(photo) : null,
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (saving) return
    saving = true
    saveError = undefined
    // While it waits the user may go on writing, and they did not accept that.
    const isWrong = nameError || cost === undefined || (cost !== null && cost > MAX_CENTS)
    const accepted = isWrong || quantity === undefined ? undefined : changesTo(cost, quantity)
    try {
      // The last analysis may be of the text before the last key.
      analysis = await analyzePrice(formula, cost ?? null)
      if (!accepted || analysis.error) return await focusFirstError(form)
      const saved = pending ? addPendingProduct(pending.id, accepted) : saveProduct(product?.id, accepted)
      onsaved(await saved, name.trim())
    } catch (error) {
      saveError = error
    } finally {
      saving = false
    }
  }
</script>

<!-- The digits go as on the numpad: 7 4 1 down the left, 8 5 2 beside them, and 6 3 on the
     right. In the document the fields follow the order in which a product is written, which
     is that of Tab. -->
<form
  bind:this={form}
  id={formId}
  onsubmit={save}
  class="grid grid-cols-3 gap-x-6 gap-y-4"
  {@attach moveInForm(i18n.t.keyboard.move)}
>
  <div class="col-span-2 col-start-2 row-start-1">
    <BarcodeField
      bind:value={barcode}
      productId={product?.id}
      focused={!product}
      onsearch={clearMatch}
      onmatch={fillMatch}
      onleave={() => nameField.focus()}
    />
  </div>
  <div class="col-start-1 row-start-1">
    <TextField
      bind:this={nameField}
      digit="7"
      Icon={Tag}
      label={t.name}
      bind:value={name}
      maxlength={200}
      error={submitted ? nameError : undefined}
    />
  </div>
  <div class="col-span-2 col-start-2 row-start-2 grid grid-cols-2 content-start gap-x-6 gap-y-4">
    <TextField
      bind:this={costField}
      digit="5"
      label={t.cost}
      bind:value={costText}
      prefix="$"
      numeric
      error={submitted ? costError : undefined}
      focused={!!product}
      hint={goesOn ? t.newCostHint : undefined}
      onaccept={goesOn ? acceptCost : undefined}
    />
    <FormulaField
      digit="6"
      label={t.price}
      bind:value={formula}
      bind:analysis
      {variables}
      analyze={(text) => analyzePrice(text, cost ?? null)}
      hint={t.priceHint}
      showsError={submitted}
    />
    <QuantityField
      bind:this={quantityField}
      digit="2"
      initial={initial?.quantity ?? 0}
      bind:value={quantity}
      showsError={submitted}
    />
    <!-- Beside the text box, below the line of its label. -->
    <div class="mt-7 flex flex-wrap items-start gap-3">
      <Button primary digit="3" submits={formId} label={i18n.t.common.save} />
      <Button Icon={Search} action="search" label={t.onlinePrices.title} onclick={() => priceDialog.open()} />
    </div>
    <div class="col-span-2 flex flex-col gap-4">
      {#if initial && quantity?.kind === QuantityChangeKindCount && network.missing}
        <p role="status">{i18n.t.devices.missing.count(network.missing.names, network.missing.count)}</p>
      {/if}
      <PriceBreakdown {analysis} costCents={cost} />
      {#if saveError}<ErrorMessage error={saveError} />{/if}
      <p class="text-sm text-ink-muted">{i18n.t.keyboard.placesHint}</p>
    </div>
  </div>
  <div class="col-start-1 row-start-2">
    <PhotoField bind:src={photo} />
  </div>
</form>

<!-- Out of the form, because it has one of its own. -->
<PriceSearchDialog
  bind:this={priceDialog}
  {barcode}
  {name}
  costCents={cost}
  priceCents={analysis?.calculation?.priceCents}
  onuse={(cents) => (formula = formatForField(cents))}
/>
