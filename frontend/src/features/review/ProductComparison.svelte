<script lang="ts">
  import { ImageOff } from '@lucide/svelte'
  import { untrack } from 'svelte'
  import type { ProductConflict, ProductDecision } from '$contract'
  import { formatMoney } from '$shared/money'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { hrefTo, paths } from '$shared/routing/paths'
  import Button from '$shared/ui/Button.svelte'
  import { distinguishProducts, joinProducts, settleProduct } from './api'
  import { chooseDefaults, chooseSide, optionsOf } from './choices'
  import Comparison from './Comparison.svelte'
  import ComparisonRow from './ComparisonRow.svelte'

  type Props = {
    /** Another conflict is another component. */
    conflict: ProductConflict
    ondecided: (isElsewhere: boolean) => void
  }

  const FIELDS = ['isDeleted', 'imageUrl', 'name', 'barcode', 'price', 'quantity'] as const

  let { conflict, ondecided }: Props = $props()

  const t = $derived(i18n.t.review)
  const {
    products: [product, other],
    revision,
    sides,
  } = untrack(() => conflict)

  let chosen = $state(chooseDefaults(FIELDS, sides))
  let submitted = $state(false)

  const isDeleting = $derived(chosen.isDeleted !== undefined && sides[chosen.isDeleted].isDeleted!.value)
  // The first two sides are those of the products.
  const canAdd = other !== undefined && sides[0].quantity !== null
  const quantityError = $derived(submitted && canAdd && chosen.quantity === undefined ? t.chooseQuantity : undefined)

  function decision(): ProductDecision {
    const versionOf = (field: 'name' | 'barcode' | 'price' | 'imageUrl') =>
      chosen[field] === undefined ? null : sides[chosen[field]][field]!.version
    return {
      revision,
      name: versionOf('name'),
      barcode: versionOf('barcode'),
      price: versionOf('price'),
      image: versionOf('imageUrl'),
      // Adding the units is not one of the sides, and neither is a quantity that nobody disputes.
      quantity: chosen.quantity === undefined ? null : (sides[chosen.quantity]?.quantity?.value ?? null),
      isDeleted: chosen.isDeleted === undefined ? null : isDeleting,
    }
  }

  async function save(): Promise<boolean> {
    submitted = true
    if (quantityError) return false
    if (other) await joinProducts(product.id, { otherId: other.id, ...decision() })
    else await settleProduct(product.id, decision())
    return true
  }

  async function saveToEdit(): Promise<boolean> {
    if (!(await save())) return false
    location.hash = hrefTo(paths.product, { product: product.id, from: 'review' })
    return true
  }

  async function distinguish(): Promise<boolean> {
    await distinguishProducts(product.id, other.id)
    return true
  }

  const digitAfter = (count: number) =>
    sides.length + count > 9 ? undefined : (String(sides.length + count) as PlaceDigit)

  const text = $derived.by(() => {
    if (!other) return sides.some(({ isDeleted }) => isDeleted) ? t.deletedInOne : t.changed
    if (product.barcode && product.barcode === other.barcode) return t.sameBarcode(product.barcode)
    return t.sameName(product.name)
  })
</script>

<Comparison
  title={other ? t.isSameProduct : product.name}
  {text}
  imageUrl={other ? undefined : product.imageUrl}
  {sides}
  saveLabel={other ? t.itIsTheSame : i18n.t.common.save}
  onchooseall={(side) => chooseSide(chosen, FIELDS, sides, side)}
  onsave={save}
  {ondecided}
>
  {#snippet rows()}
    <ComparisonRow label={t.product} options={optionsOf(sides, 'isDeleted')} bind:chosen={chosen.isDeleted}>
      {#snippet option(isDeleted)}{isDeleted ? t.deleteIt : t.keepIt}{/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.inventory.photo}
      options={optionsOf(sides, 'imageUrl')}
      bind:chosen={chosen.imageUrl}
      disabled={isDeleting}
    >
      {#snippet option(url, side)}
        {#if url}
          <img src={url} alt={t.photoOf(side + 1)} class="size-24 rounded-md object-cover" draggable="false" />
        {:else}
          <ImageOff size={24} strokeWidth={1.5} aria-hidden="true" class="text-ink-muted" />
          <span class="text-sm text-ink-muted">{t.photoToCome}</span>
        {/if}
      {/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.inventory.name}
      options={optionsOf(sides, 'name')}
      bind:chosen={chosen.name}
      disabled={isDeleting}
    >
      {#snippet option(name)}{name}{/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.inventory.barcode}
      options={optionsOf(sides, 'barcode')}
      bind:chosen={chosen.barcode}
      disabled={isDeleting}
    >
      {#snippet option(barcode)}{barcode || t.withoutBarcode}{/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={t.price}
      options={optionsOf(sides, 'price')}
      bind:chosen={chosen.price}
      disabled={isDeleting}
    >
      {#snippet option({ priceCents, costCents, formula })}
        <span class="font-semibold tabular-nums">
          {priceCents === null ? i18n.t.inventory.withoutPrice : formatMoney(priceCents)}
        </span>
        <span class="text-sm text-ink-muted">
          {costCents === null ? formula : t.costAnd(formatMoney(costCents), formula)}
        </span>
      {/snippet}
    </ComparisonRow>
    <ComparisonRow
      label={i18n.t.inventory.quantity}
      options={optionsOf(sides, 'quantity')}
      extra={canAdd ? t.addUnits(product.quantity + other.quantity) : undefined}
      bind:chosen={chosen.quantity}
      hint={canAdd ? t.quantityHint : undefined}
      error={quantityError}
      disabled={isDeleting}
    >
      {#snippet option(quantity)}
        <span class="tabular-nums">{quantity.toLocaleString(i18n.language)}</span>
      {/snippet}
    </ComparisonRow>
  {/snippet}
  {#snippet actions(decide)}
    {#if other}
      <Button digit={digitAfter(1)} label={t.areDistinct} onclick={() => decide(distinguish)} />
    {/if}
    {#if !isDeleting}
      <Button digit={digitAfter(other ? 2 : 1)} label={t.saveAndEdit} onclick={() => decide(saveToEdit)} />
    {/if}
  {/snippet}
</Comparison>
