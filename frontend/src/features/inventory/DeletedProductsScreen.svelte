<script lang="ts">
  import { ArchiveRestore } from '@lucide/svelte'
  import type { Product } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { getDeletedProducts, restoreProduct } from './api'
  import ProductCard from './ProductCard.svelte'
  import ProductList from './ProductList.svelte'
  import { ProductPages } from './productPages.svelte'

  const t = $derived(i18n.t.inventory)

  const pages = new ProductPages(getDeletedProducts)

  let toRestore = $state.raw<Product>()
  let restoreDialog: ConfirmDialog
  let list: ProductList

  function askToRestore(product: Product) {
    toRestore = product
    restoreDialog.open()
  }
</script>

<ProductList
  bind:this={list}
  title={t.deleted}
  path={paths.deletedProducts}
  backHref={hrefTo(paths.inventory)}
  {pages}
  emptyText={(search) => (search ? t.noMatches(search) : t.deletedEmpty)}
>
  {#snippet actions()}
    <!-- It adds the product to the inventory, so it has the key of adding. -->
    <Button
      iconOnly="right"
      Icon={ArchiveRestore}
      action="add"
      label={t.restore}
      disabled={!pages.selected}
      onclick={() => pages.selected && askToRestore(pages.selected)}
    />
  {/snippet}
  {#snippet card(product)}
    <ProductCard
      {product}
      search={pages.current?.search ?? ''}
      selected={product === pages.selected}
      onopen={() => askToRestore(product)}
    />
  {/snippet}
</ProductList>

<ConfirmDialog
  bind:this={restoreDialog}
  danger={false}
  question={toRestore ? t.restoreQuestion(toRestore.name) : ''}
  warning={t.restoreWarning}
  confirmLabel={t.restore}
  action={async () => {
    if (toRestore) await restoreProduct(toRestore.id)
  }}
  onsuccess={() => list.refresh()}
/>
