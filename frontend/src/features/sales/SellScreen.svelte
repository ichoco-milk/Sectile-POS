<script lang="ts">
  import { PackageOpen, ReceiptText, Trash2 } from '@lucide/svelte'
  import type { Payment, PaymentSettings, Product, Sale } from '$contract'
  import { getProduct, getProductsByBarcode, looksLikeBarcode } from '$features/inventory'
  import { getPaymentSettings } from '$features/payments'
  import { ApiError } from '$shared/api/client'
  import { formatMoment } from '$shared/dates'
  import { formatMoney } from '$shared/money'
  import { errorText } from '$shared/i18n/errorText'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { onScan } from '$shared/keyboard/scanner'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { saveSale } from './api'
  import { cart } from './cart.svelte'
  import CartItems from './CartItems.svelte'
  import ChargeDialog from './ChargeDialog.svelte'
  import LastSale from './LastSale.svelte'
  import ProductField from './ProductField.svelte'
  import QuestionDialog from './QuestionDialog.svelte'
  import { addToCart, questions } from './questions.svelte'

  const t = $derived(i18n.t.sales)

  let field: ProductField
  let cartItems = $state<CartItems>()
  let chargeDialog: ChargeDialog
  let clearDialog: ConfirmDialog

  let settings = $state.raw<PaymentSettings>()
  let lastSale = $state.raw<Sale>()
  /** Why the last thing that the user did was not done. */
  let problem = $state<string>()

  function add(product: Product, quantity: number) {
    problem = undefined
    lastSale = undefined
    addToCart(product, quantity)
  }

  // One after the other, so that they stay in the order in which they were scanned.
  let adding = Promise.resolve()

  function addBarcode(scanned: string, quantity: number) {
    adding = adding.then(async () => {
      // The customer takes something else, or the next one is here already.
      if (!(await chargeDialog.leave())) return
      try {
        const { barcode, products } = await getProductsByBarcode(scanned)
        if (products.length > 1) questions.add({ kind: 'repeated', barcode, products, quantity })
        else if (products.length === 1) add(products[0], quantity)
        else if (!cart.addAgain(barcode, quantity)) questions.add({ kind: 'unknown', barcode, quantity })
      } catch (cause) {
        problem = t.notAdded(scanned, errorText(cause))
      }
    })
  }

  const sellUnlisted = (name: string, quantity: number) => questions.add({ kind: 'unlisted', name, barcode: '', quantity })

  /** Starts from what is written, if the user began by looking for it. */
  function askUnlisted() {
    const { search } = field.read()
    const quantity = field.takeQuantity() ?? field.read().quantity ?? 1
    if (!looksLikeBarcode(search)) return sellUnlisted(search, quantity)
    field.clear()
    addBarcode(search, quantity)
  }

  $effect(() => onScan((barcode) => addBarcode(barcode, field.takeQuantity() ?? 1)))

  /** The user may come from scanning in the home screen, or from the inventory, from changing a product or adding the one that was missing. */
  async function comeBack() {
    const id = route.params.get('product')
    const barcode = route.params.get('barcode')
    const quantity = Number(route.params.get('quantity')) || 1
    // Otherwise reloading the page would add it again.
    history.replaceState(null, '', hrefTo(paths.sell))
    await cart.refresh()
    if (barcode) addBarcode(barcode, 1)
    if (!id) return
    try {
      add(await getProduct(id), quantity)
    } catch (cause) {
      problem = errorText(cause)
    }
  }
  void comeBack()

  async function charge() {
    await adding
    if (cart.items.length === 0 || questions.current) return
    try {
      settings ??= await getPaymentSettings()
    } catch (cause) {
      problem = errorText(cause)
      return
    }
    problem = undefined
    chargeDialog.open()
  }

  async function pay(payment: Payment) {
    const items = cart.items.map(({ productId, name, quantity, priceCents, unlisted }) => ({
      productId,
      name,
      quantity,
      priceCents,
      isUnlisted: unlisted !== undefined,
      barcode: unlisted?.barcode ?? '',
    }))
    try {
      lastSale = await saveSale(cart.id, { items, payments: [payment] })
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === 'sale_exists') cart.useAnotherId()
      throw cause
    }
    cart.clear()
  }

  const focusField = () => field.focus()

  /** The mouse leaves the focus where the next product is written. */
  function keepFocus(event: MouseEvent) {
    if (event.target instanceof Element && event.target.closest('input, a')) return
    event.preventDefault()
    field.focus()
  }
</script>

<Screen isForm hasOwnScroll title={t.sell} backHref={hrefTo(paths.home)}>
  {#snippet actions()}
    <Button
      iconOnly="right"
      Icon={Trash2}
      danger
      action="clear"
      label={t.clear}
      disabled={cart.items.length === 0}
      onclick={() => clearDialog.open()}
    />
  {/snippet}

  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <main class="flex min-h-0 flex-1 flex-col gap-4" onmousedown={keepFocus}>
    <div class="flex gap-3">
      <div class="min-w-0 flex-1">
        <ProductField
          bind:this={field}
          onchoose={add}
          onbarcode={addBarcode}
          onunlisted={sellUnlisted}
          onquantity={(quantity) => cart.setQuantity(cart.selectedIndex, quantity)}
          onstep={(units) => cartItems?.step(units)}
          onaccept={charge}
        />
      </div>
      <Button action="sellUnlisted" Icon={PackageOpen} label={t.unlisted.title} onclick={askUnlisted} />
    </div>
    {#if problem}<p role="alert" class="font-semibold text-danger">{problem}</p>{/if}
    {#if cart.isIncomplete}<p role="alert" class="font-semibold text-danger">{t.incomplete}</p>{/if}
    {#if cart.isFromBefore}<p class="text-ink-muted">{t.fromBefore(formatMoment(cart.startedAt))}</p>{/if}

    <div class="min-h-0 flex-1 overflow-y-auto rounded-xl bg-surface shadow-card">
      {#if cart.items.length > 0}
        <CartItems bind:this={cartItems} />
      {:else}
        <div class="flex h-full flex-col justify-center p-6">
          {#if lastSale}
            <LastSale sale={lastSale} />
          {:else}
            <div class="mx-auto flex max-w-md flex-col items-center gap-3 text-center text-ink-muted">
              <ReceiptText size={48} strokeWidth={1.5} aria-hidden="true" />
              <p class="text-lg font-semibold text-ink">{t.start}</p>
              <p>{t.tips}</p>
            </div>
          {/if}
        </div>
      {/if}
    </div>

    <div class="flex items-center justify-end gap-6">
      {#if cart.units > 0}<span class="mr-auto text-ink-muted">{i18n.t.inventory.units(cart.units)}</span>{/if}
      <p class="flex items-baseline gap-3">
        <span class="font-semibold">{t.total}</span>
        <output class="text-4xl font-bold tabular-nums">{formatMoney(cart.totalCents)}</output>
      </p>
      <Button primary isDefault label={t.charge} disabled={cart.items.length === 0} onclick={charge} />
    </div>
  </main>
</Screen>

<QuestionDialog onwritten={() => field.clear()} onend={focusField} />

<ChargeDialog
  bind:this={chargeDialog}
  totalCents={cart.totalCents}
  cashStepCents={settings?.cashStepCents ?? 1}
  transferAlias={settings?.transferAlias ?? ''}
  onpay={pay}
  onclose={focusField}
/>

<ConfirmDialog
  bind:this={clearDialog}
  question={t.clearQuestion}
  warning={t.clearWarning}
  confirmLabel={t.clearConfirm}
  action={async () => cart.clear()}
  onsuccess={() => {}}
  onclose={focusField}
/>
