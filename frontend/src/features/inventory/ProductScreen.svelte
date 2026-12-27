<script lang="ts">
  import { Split } from '@lucide/svelte'
  import type { ProductToChange, Variable } from '$contract'
  import { onArrival } from '$features/devices'
  import { getVariables } from '$features/variables'
  import { ApiError } from '$shared/api/client'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getProduct, getProducts } from './api'
  import { looksLikeBarcode } from './barcodeSearch.svelte'
  import ProductForm from './ProductForm.svelte'

  // Each product is a new screen, so what the address says is read once.
  const id = route.params.get('product') || undefined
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

  async function load() {
    const [variables, product] = await Promise.all([getVariables(), id ? getProduct(id) : undefined])
    return { variables, product, initialFormula: product?.formula || (await lastFormula(variables)) }
  }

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
  title={id ? t.edit : t.add}
  {backHref}
  onback={hasChanges ? () => leaveTo(backHref) : undefined}
>
  {#snippet actions()}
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
    {:then { variables, product, initialFormula }}
      <ProductForm
        {product}
        {initialBarcode}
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
