<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { formatForField, MAX_CENTS, parseCents } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { cart, MAX_QUANTITY } from './cart.svelte'
  import { questions } from './questions.svelte'
  import { findSame, listKnown } from './unlisted'

  type Props = {
    /** That of the form, for its button. */
    id: string
    /** What the user wrote to look for it, or empty. */
    name: string
    /** What was scanned, or empty. */
    barcode: string
    quantity: number
    /** Runs once it is in the sale. */
    onadded: () => void
  }

  let { id, name: initialName, barcode, quantity, onadded }: Props = $props()

  const t = $derived(i18n.t.sales)

  let form: HTMLFormElement
  let nameField: TextField
  let priceField: TextField

  // svelte-ignore state_referenced_locally
  let name = $state(initialName)
  let priceText = $state('')
  // Scanning it again meanwhile adds to it.
  let quantityText = $derived(String(quantity))
  let submitted = $state(false)
  let isAdding = false

  const known = listKnown()

  const nameError = $derived(name.trim() ? undefined : i18n.t.common.required)
  const price = $derived(parseCents(priceText))
  const priceError = $derived.by(() => {
    if (price === null) return i18n.t.common.required
    if (price === undefined) return i18n.t.common.invalidNumber
    return price > MAX_CENTS ? i18n.t.common.tooLarge : undefined
  })
  const isQuantity = (text: string) => /^\d{1,6}$/.test(text.trim()) && Number(text) >= 1 && Number(text) <= MAX_QUANTITY
  const quantityError = $derived(
    isQuantity(quantityText) ? undefined : t.unlisted.quantityError(MAX_QUANTITY.toLocaleString(i18n.language)),
  )

  onMount(async () => {
    // Opening the dialog gives the focus to its first field.
    await tick()
    if (name) priceField.focus()
    else nameField.focus()
    await fillKnown()
  })

  /** Fills in what is still empty, if it was sold before. */
  async function fillKnown() {
    const same = findSame(await known, name, barcode)
    if (!same) return
    if (!name.trim()) {
      name = same.name
      if (nameField.hasFocus()) priceField.focus()
    }
    if (!priceText) priceText = formatForField(same.priceCents)
  }

  function writeQuantity(text: string) {
    quantityText = text
    if (isQuantity(text)) questions.setQuantity(Number(text))
  }

  function acceptName() {
    if (name.trim() && !priceText) priceField.focus()
    else form.requestSubmit()
  }

  async function add(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (isAdding) return
    if (nameError || priceError || quantityError || price == null) return focusFirstError(form)
    // While it waits, the user may go on writing.
    const [accepted, units] = [name.trim(), Number(quantityText)]
    isAdding = true
    const productId = findSame(await known, accepted, barcode)?.id ?? crypto.randomUUID()
    cart.add({ id: productId, name: accepted }, price, units, { isPriceAsked: true, unlisted: { barcode } })
    onadded()
  }
</script>

<p class="text-ink-muted">{t.unlisted.explanation}</p>
<form
  bind:this={form}
  {id}
  onsubmit={add}
  class="mt-4 grid grid-cols-2 gap-4"
  {@attach moveInForm(i18n.t.keyboard.move)}
>
  <div class="col-span-2">
    <TextField
      bind:this={nameField}
      digit="7"
      label={i18n.t.inventory.name}
      bind:value={name}
      maxlength={200}
      error={submitted ? nameError : undefined}
      onaccept={acceptName}
    />
  </div>
  <TextField
    digit="4"
    label={t.unlisted.quantity}
    numeric
    bind:value={() => quantityText, writeQuantity}
    error={submitted ? quantityError : undefined}
  />
  <TextField
    bind:this={priceField}
    digit="5"
    label={t.price}
    prefix="$"
    numeric
    bind:value={priceText}
    error={submitted ? priceError : undefined}
  />
</form>
