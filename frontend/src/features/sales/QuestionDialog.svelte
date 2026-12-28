<script lang="ts">
  import type { Product } from '$contract'
  import { MAX_CENTS, parseCents } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { cart } from './cart.svelte'
  import ProductChoice from './ProductChoice.svelte'
  import { addToCart, questions } from './questions.svelte'
  import UnlistedForm from './UnlistedForm.svelte'

  type Props = {
    /** Runs after adding something that was written, and is not in the inventory. */
    onwritten: () => void
    /** Runs when there is nothing else to ask. */
    onend: () => void
  }

  let { onwritten, onend }: Props = $props()

  const t = $derived(i18n.t.sales)
  const formId = $props.id()

  // Derived, so that another one that arrives meanwhile does not start this one again.
  const question = $derived(questions.current)

  const title = $derived.by(() => {
    if (question?.kind === 'price') return question.product.name
    if (question?.kind === 'unlisted') return t.unlisted.title
    return question?.kind === 'repeated' ? t.repeatedTitle : t.unknownTitle
  })

  let dialog: Dialog
  let priceText = $state('')
  let submitted = $state(false)

  const price = $derived(parseCents(priceText))
  const priceError = $derived.by(() => {
    if (price === null) return i18n.t.common.required
    if (price === undefined) return i18n.t.common.invalidNumber
    return price > MAX_CENTS ? i18n.t.common.tooLarge : undefined
  })

  $effect(() => {
    if (!question) return
    priceText = ''
    submitted = false
    dialog.open()
  })

  function answerPrice(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (question?.kind !== 'price' || priceError || price == null) return
    cart.add(question.product, price, question.quantity, { isPriceAsked: true })
    dialog.close()
  }

  function choose(product: Product) {
    if (question) addToCart(product, question.quantity)
    dialog.close()
  }

  function sellUnlisted() {
    if (question?.kind !== 'unknown') return
    const { barcode, quantity } = question
    questions.replace({ kind: 'unlisted', name: '', barcode, quantity })
  }

  function onadded() {
    if (question?.kind === 'unlisted' && !question.barcode) onwritten()
    dialog.close()
  }

  function onclose() {
    questions.next()
    if (!questions.current) onend()
  }

  /** Goes to the form of a new product, which comes back to the sale. */
  function addToInventory() {
    if (question?.kind !== 'unknown') return
    const { barcode, quantity } = question
    // Leaving the screen takes the dialog away without closing it.
    questions.next()
    location.hash = hrefTo(paths.product, { search: barcode, sell: quantity })
  }
</script>

<Dialog bind:this={dialog} {title} {onclose}>
  {#if question?.kind === 'price'}
    <p class="text-ink-muted">{t.priceWarning}</p>
    <form id={formId} onsubmit={answerPrice} class="mt-4">
      <TextField
        label={t.price}
        prefix="$"
        numeric
        bind:value={priceText}
        error={submitted ? priceError : undefined}
      />
    </form>
  {:else if question?.kind === 'repeated'}
    <p class="text-ink-muted wrap-anywhere">{t.repeatedBarcode(question.barcode)}</p>
    <ProductChoice products={question.products} onchoose={choose} />
  {:else if question?.kind === 'unlisted'}
    <UnlistedForm id={formId} name={question.name} barcode={question.barcode} quantity={question.quantity} {onadded} />
  {:else if question}
    <p class="text-ink-muted wrap-anywhere">{t.unknownBarcode(question.barcode)}</p>
    <div class="mt-4 flex flex-col gap-2">
      <Button primary isDefault label={t.addToInventory} onclick={addToInventory} />
      <Button action="quick" label={t.unlisted.title} onclick={sellUnlisted} />
    </div>
  {/if}
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    {#if question?.kind === 'price' || question?.kind === 'unlisted'}
      <Button primary submits={formId} label={t.addToSale} />
    {/if}
  {/snippet}
</Dialog>
