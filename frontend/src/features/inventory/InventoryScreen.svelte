<script lang="ts">
  import { ArchiveRestore, FileSpreadsheet, PackagePlus, Plus, Trash2 } from '@lucide/svelte'
  import type { PendingProduct, Product } from '$contract'
  import { network, onArrival } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { onScan } from '$shared/keyboard/scanner'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { deleteProduct, getPendingProducts, getProducts, getProductsByBarcode } from './api'
  import { looksLikeBarcode } from './barcodeSearch.svelte'
  import PendingDialog from './PendingDialog.svelte'
  import ProductCard from './ProductCard.svelte'
  import ProductList from './ProductList.svelte'
  import { ProductPages } from './productPages.svelte'
  import StockDialog from './StockDialog.svelte'

  const t = $derived(i18n.t.inventory)

  const pages = new ProductPages(getProducts)
  // Where to come back to from a product.
  const place = $derived({ page: pages.current?.page ?? 1, search: route.params.get('search') ?? '' })

  let toDelete = $state.raw<Product>()
  let deleteDialog: ConfirmDialog
  let list: ProductList
  let stockDialog: StockDialog

  /** What was sold without being here. */
  let pending = $state.raw<PendingProduct[]>([])
  let pendingDialog: PendingDialog

  async function loadPending() {
    // If it fails, so does the list of products, which says it.
    pending = await getPendingProducts().catch(() => pending)
  }
  void loadPending()
  onArrival(loadPending)

  /** Opens what was scanned, or the form to add it. */
  async function openBarcode(scanned: string) {
    let href: string
    try {
      const { barcode, products } = await getProductsByBarcode(scanned)
      if (products.length === 0) href = hrefTo(paths.product, { ...place, barcode })
      else if (products.length === 1) href = hrefTo(paths.product, { ...place, product: products[0].id })
      // Two PCs used it for different products, and the user has to see them.
      else href = hrefTo(paths.inventory, { search: barcode })
    } catch {
      // The search says what happens.
      href = hrefTo(paths.inventory, { search: scanned })
    }
    location.hash = href
  }

  $effect(() => onScan((barcode) => void openBarcode(barcode), { inDialogs: false }))

  function emptyText(search: string) {
    if (!search) return t.empty
    return looksLikeBarcode(search) ? t.noBarcode(search) : t.noMatches(search)
  }

  const deleteWarning = $derived.by(() => {
    if (!network.missing) return t.deleteWarning
    const { names, count } = network.missing
    return `${t.deleteWarning} ${i18n.t.devices.missing.delete(names, count)}`
  })

  function askToDelete(product: Product) {
    toDelete = product
    deleteDialog.open()
  }
</script>

<ProductList
  bind:this={list}
  title={t.title}
  path={paths.inventory}
  backHref={hrefTo(paths.home)}
  {pages}
  {emptyText}
>
  {#snippet actions()}
    {#if pending.length > 0}
      <Button
        iconOnly="right"
        Icon={Plus}
        badge={pending.length}
        action="add"
        label={t.pending.add(pending.length)}
        onclick={() => pendingDialog.open()}
      />
    {:else}
      <Button iconOnly="right" Icon={Plus} action="add" label={t.add} href={hrefTo(paths.product, place)} />
    {/if}
    <Button
      iconOnly="right"
      Icon={PackagePlus}
      action="quick"
      label={t.addStock}
      disabled={!pages.selected}
      onclick={() => pages.selected && stockDialog.open(pages.selected.id, pages.selected.name)}
    />
    <Button
      iconOnly="right"
      Icon={Trash2}
      danger
      action="remove"
      label={i18n.t.common.delete}
      disabled={!pages.selected}
      onclick={() => pages.selected && askToDelete(pages.selected)}
    />
    <Button
      iconOnly="right"
      Icon={ArchiveRestore}
      action="showDeleted"
      label={t.deleted}
      href={hrefTo(paths.deletedProducts)}
    />
    <Button iconOnly="right" Icon={FileSpreadsheet} action="excel" label={i18n.t.excel.open} href={hrefTo(paths.excel)} />
  {/snippet}
  {#snippet card(product)}
    <ProductCard
      {product}
      search={pages.current?.search ?? ''}
      href={hrefTo(paths.product, { ...place, product: product.id })}
      selected={product === pages.selected}
      deleting={product.id === toDelete?.id}
      ondelete={() => askToDelete(product)}
    />
  {/snippet}
</ProductList>

<PendingDialog bind:this={pendingDialog} {pending} addHref={hrefTo(paths.product, place)} />

<StockDialog bind:this={stockDialog} onsaved={() => list.refresh()} />

<ConfirmDialog
  bind:this={deleteDialog}
  question={toDelete ? i18n.t.common.deleteQuestion(toDelete.name) : ''}
  warning={deleteWarning}
  confirmLabel={i18n.t.common.delete}
  action={async () => {
    if (toDelete) await deleteProduct(toDelete.id)
  }}
  onsuccess={() => list.refresh()}
  onclose={() => (toDelete = undefined)}
/>
