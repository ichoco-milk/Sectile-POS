<script lang="ts">
  import { SkipForward, Split, Trash2 } from '@lucide/svelte'
  import type { PendingProduct, ProductToChange, Variable } from '$contract'
  import { onArrival } from '$features/devices'
  import { getVariables } from '$features/variables'
  import { ApiError } from '$shared/api/client'
  import { formatForField, formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { dismissPendingProduct, getPendingProducts, getProduct, getProducts } from './api'
  import { looksLikeBarcode } from './barcodeSearch.svelte'
  import ProductForm from './ProductForm.svelte'

  // Each product is a new screen, so what the address says is read once.
  const id = route.params.get('product') || undefined
  // What was sold without being in the inventory, if the user is adding all that is so.
  const pendingId = route.params.get('pending')
  const page = Number(route.params.get('page')) || 1
  const search = route.params.get('search') ?? ''
  // How many units a sale is waiting for, if the user comes from there.
  const toSell = route.params.get('sell')
  // Whether the user comes from choosing between what several PCs said of it.
  const isReviewing = route.params.get('from') === 'review'
  // Scanning what the inventory does not have leads here, to add it. In a sale, it is always a barcode.
  let initialBarcode = $state(route.params.get('barcode') ?? (toSell || looksLikeBarcode(search) ? search : ''))

  const t = $derived(i18n.t.inventory)

  /** The inventory, with the product selected. A new one is the first of all. */
  const hrefToInventory = (product: string) =>
    hrefTo(paths.inventory, id ? { page, search, product } : { page: 1, product })

  /** Those that are still to be added. Only the user who came to add them has to see them. */
  let queue = $state.raw<PendingProduct[]>([])
  const position = $derived(queue.findIndex((pending) => pending.id === pendingId))

  async function load() {
    const [variables, product, pending] = await Promise.all([
      getVariables(),
      id ? getProduct(id) : undefined,
      id ? undefined : findPending(),
    ])
    const initialFormula = pending
      ? formatForField(pending.priceCents)
      : product?.formula || (await lastFormula(variables))
    return { variables, product, pending, initialFormula }
  }

  /** Returns what the form is to add, if it was sold before. Whoever scans it again may not remember. */
  async function findPending(): Promise<PendingProduct | undefined> {
    if (!pendingId) {
      if (!initialBarcode) return undefined
      // Without the answer it is one more product, as if it had not been sold.
      const list = await getPendingProducts().catch(() => [])
      return list.find(({ barcode }) => barcode === initialBarcode)
    }
    queue = await getPendingProducts()
    const pending = queue.find(({ id }) => id === pendingId)
    // Another PC was faster.
    if (!pending) goTo(queue.at(0))
    return pending
  }

  /** Goes on to add another one. Without any, it ends in the inventory, with the last one that was added. */
  function goTo(next: PendingProduct | undefined, added = '') {
    location.hash = next
      ? hrefTo(paths.product, { pending: next.id })
      : hrefTo(paths.inventory, { page: 1, product: added })
  }

  /** The one after this one or, after the last, the first of those that were left for later. */
  const following = $derived(queue[(position + 1) % queue.length] as PendingProduct | undefined)

  /** Goes on after this one, which is no longer pending. */
  const goOn = (added?: string) => goTo(following?.id === pendingId ? undefined : following, added)

  let dismissDialog: ConfirmDialog

  /** The formula of the newest product whose price depends on its cost, to load many alike. */
  async function lastFormula(variables: Variable[]) {
    const { products } = await getProducts(1)
    const last = products.find(({ usesCost }) => usesCost)
    return last?.formula ?? (variables.some(({ name }) => name === 'IVA') ? 'IVA' : '')
  }

  let loading = $state.raw(load())

  let hasChanges = $state(false)
  /** The last one that was added here, to add many in a row. */
  let added = $state.raw<{ id: string; name: string }>()
  let leaveDialog: ConfirmDialog
  // Where the user is going, if they are asked about what they did not save.
  let leaveHref = $state('')

  function leaveTo(href: string) {
    leaveHref = href
    if (hasChanges) leaveDialog.open()
    else location.hash = href
  }

  /** What another PC did with the product while the user was writing. */
  let news = $state<'changed' | 'deleted'>()

  function reload() {
    news = undefined
    loading = load()
  }

  onArrival(async () => {
    if (!id) return
    try {
      const { product } = await loading
      const latest = await getProduct(id)
      if (!product) return
      const isChanged = product.revision !== latest.revision
      // The photo of a change comes after it.
      if (!hasChanges && (isChanged || product.imageUrl !== latest.imageUrl)) reload()
      else if (hasChanges && isChanged && !isSame(product, latest)) news = 'changed'
    } catch (error) {
      // Of any other error, saving will tell.
      if (error instanceof ApiError && error.code === 'not_found') news = 'deleted'
    }
  })

  /** Compares what saving may replace. The quantity does not count, because what others sell is added. */
  const isSame = (a: ProductToChange, b: ProductToChange) =>
    a.name === b.name &&
    a.barcode === b.barcode &&
    a.costCents === b.costCents &&
    a.formula === b.formula &&
    a.imageUrl === b.imageUrl

  const backHref = $derived.by(() => {
    if (toSell) return hrefTo(paths.sell)
    if (isReviewing) return hrefTo(paths.review)
    if (id || added) return hrefToInventory(id ?? added!.id)
    return hrefTo(paths.inventory, { page, search })
  })

  function onsaved(product: string, name: string) {
    if (toSell) location.hash = hrefTo(paths.sell, { product, quantity: toSell })
    else if (pendingId) goOn(product)
    else if (id) location.hash = isReviewing ? backHref : hrefToInventory(product)
    else {
      // Ready for the next one.
      added = { id: product, name }
      initialBarcode = ''
      // While the empty form loads, there is nothing to lose.
      hasChanges = false
      loading = load()
    }
  }
</script>

<Screen
  isForm
  title={pendingId ? t.pending.title(queue.length) : id ? t.edit : t.add}
  {backHref}
  onback={hasChanges ? () => leaveTo(backHref) : undefined}
>
  {#snippet actions()}
    {#if position >= 0}
      {#if queue.length > 1}
        <Button
          iconOnly="right"
          action="skip"
          Icon={SkipForward}
          label={t.pending.later}
          onclick={() => following && leaveTo(hrefTo(paths.product, { pending: following.id }))}
        />
      {/if}
      <Button iconOnly="right" Icon={Trash2} danger label={t.pending.dismiss} onclick={() => dismissDialog.open()} />
    {/if}
    {#await loading then { product }}
      {#if product?.canSeparate}
        <Button
          iconOnly="right"
          Icon={Split}
          label={t.separate}
          onclick={() => leaveTo(hrefTo(paths.separate, { product: product.id }))}
        />
      {/if}
    {:catch}<!-- The form says it. -->{/await}
  {/snippet}
  <main>
    {#if news}
      <div role="status" class="mb-5 flex items-center gap-4 rounded-xl bg-surface px-4 py-3 shadow-card">
        <p class="flex-1 font-semibold">{news === 'deleted' ? t.deletedElsewhere : t.changedElsewhere}</p>
        {#if news === 'changed'}<Button label={t.discardMine} onclick={reload} />{/if}
      </div>
    {/if}
    {#if added}<p role="status" class="mb-4 font-semibold text-accent">{t.added(added.name)}</p>{/if}
    {#await loading}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:then { variables, product, pending, initialFormula }}
      {#if pending}
        <p role="status" class="mb-4 font-semibold">
          {t.pending.sold(t.units(pending.units), formatMoney(pending.priceCents))}
          <span class="font-normal text-ink-muted">{t.pending.quantityHint}</span>
        </p>
      {/if}
      <ProductForm
        {product}
        {pending}
        initialBarcode={pending?.barcode || initialBarcode}
        {initialFormula}
        {variables}
        isUrgent={toSell !== null}
        bind:hasChanges
        {onsaved}
      />
    {:catch error}
      <ErrorMessage {error} onretry={() => (loading = load())} />
    {/await}
  </main>
</Screen>

<ConfirmDialog
  bind:this={leaveDialog}
  question={i18n.t.common.leaveQuestion}
  warning={t.leaveWarning}
  confirmLabel={i18n.t.common.leaveConfirm}
  action={async () => {}}
  onsuccess={() => (location.hash = leaveHref)}
/>

<ConfirmDialog
  bind:this={dismissDialog}
  question={t.pending.dismissQuestion(queue[position]?.name ?? '')}
  warning={t.pending.dismissWarning}
  confirmLabel={t.pending.dismissConfirm}
  action={async () => {
    if (pendingId) await dismissPendingProduct(pendingId)
  }}
  onsuccess={() => goOn()}
/>
