<script lang="ts">
  import { QuantityChangeKindMove, type ProductToChange, type QuantityChange } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { getProduct, saveProduct } from './api'
  import { calculateQuantity, writeQuantity } from './quantity'

  let { onsaved }: { onsaved: () => void } = $props()

  const t = $derived(i18n.t.inventory)
  const formId = $props.id()

  let dialog: Dialog
  let field = $state<TextField>()
  let product = $state.raw<ProductToChange>()
  let name = $state('')
  let text = $state('')
  let submitted = $state(false)
  let error = $state.raw<unknown>()
  let isSaving = false
  /** The answer of another product that was opened before does not matter. */
  let lastRequest = 0

  // A number alone is how many come in. With a - before, how many go out.
  const operation = $derived(/^\d/.test(text.trim()) ? `+${text.trim()}` : text)
  const result = $derived(
    product && text.trim() !== '' ? calculateQuantity(operation, product.quantity, Math.min(0, product.quantity)) : 'required',
  )

  export async function open(id: string, productName: string) {
    const request = ++lastRequest
    product = undefined
    name = productName
    text = ''
    submitted = false
    error = undefined
    dialog.open()
    field?.focus()
    try {
      const loaded = await getProduct(id)
      if (request === lastRequest) product = loaded
    } catch (cause) {
      if (request === lastRequest) error = cause
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault()
    submitted = true
    if (!product || typeof result === 'string' || isSaving) return
    isSaving = true
    error = undefined
    const { id, revision, quantity } = product
    try {
      // Without a change there is nothing to save.
      if (result !== quantity) {
        const change: QuantityChange = { kind: QuantityChangeKindMove, amount: result - quantity }
        await saveProduct(id, { revision, name: null, barcode: null, price: null, quantity: change, image: null })
      }
      dialog.close()
      onsaved()
    } catch (cause) {
      error = cause
    } finally {
      isSaving = false
    }
  }
</script>

<Dialog bind:this={dialog} title={name}>
  <p class="text-ink-muted">{product ? t.inStock(t.units(product.quantity)) : i18n.t.common.loading}</p>
  <form id={formId} onsubmit={save} class="mt-4 flex flex-col gap-4">
    <TextField
      bind:this={field}
      label={t.unitsToAdd}
      numeric
      hint={t.unitsToAddHint}
      result={typeof result === 'number' ? writeQuantity(result) : undefined}
      bind:value={text}
      error={submitted && product && typeof result === 'string' ? t.quantityErrors[result] : undefined}
    />
    {#if error}<ErrorMessage {error} />{/if}
  </form>
  {#snippet actions()}
    <Button action="leaveForm" label={i18n.t.common.cancel} onclick={() => dialog.close()} />
    <Button primary submits={formId} label={t.addStock} />
  {/snippet}
</Dialog>
