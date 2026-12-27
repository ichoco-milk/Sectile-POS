<script lang="ts">
  import { Banknote, FileCheck, Monitor, Package, ReceiptText, Settings, ShoppingCart, Variable } from '@lucide/svelte'
  import { BackupNotice } from '$features/backup'
  import { network } from '$features/devices'
  import { InvoiceNotice } from '$features/invoices'
  import { ReviewNotice } from '$features/review'
  import { cart } from '$features/sales'
  import { UpdateToast } from '$features/updates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { onScan } from '$shared/keyboard/scanner'
  import { hrefTo, paths } from '$shared/routing/paths'
  import KeypadGrid, { type KeypadOption } from '$shared/ui/KeypadGrid.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import ClockNotice from './ClockNotice.svelte'
  import DatabaseStatus from './DatabaseStatus.svelte'

  const t = $derived(i18n.t.home)

  /** How the PCs are, if there is or there was more than this one. */
  const devices = $derived.by(() => {
    if (network.current?.wasRemoved) return i18n.t.devices.removedShort
    if (!network.current?.isJoined) return undefined
    const { devices, unsharedChanges } = network.current
    if (unsharedChanges > 0) return i18n.t.devices.unsharedCount(unsharedChanges)
    return i18n.t.devices.connectedCount(devices.length - (network.missing?.count ?? 0), devices.length)
  })

  // The first product of a customer opens the sale by itself.
  $effect(() => onScan((barcode) => (location.hash = hrefTo(paths.sell, { barcode })), { inDialogs: false }))

  const options: KeypadOption[] = $derived([
    {
      digits: ['7', '8'],
      label: t.sell,
      value: cart.items.length > 0 ? t.unfinishedSale : undefined,
      Icon: ShoppingCart,
      primary: true,
      href: hrefTo(paths.sell),
    },
    { digits: ['9'], label: t.invoices, Icon: FileCheck, tone: 'pink', href: hrefTo(paths.invoices) },
    { digits: ['4'], label: t.paymentMethods, Icon: Banknote, tone: 'violet', href: hrefTo(paths.payments) },
    { digits: ['5'], label: t.devices, value: devices, Icon: Monitor, tone: 'blue', href: hrefTo(paths.devices) },
    { digits: ['6'], label: t.inventory, Icon: Package, tone: 'amber', href: hrefTo(paths.inventory) },
    { digits: ['1'], label: t.sales, Icon: ReceiptText, tone: 'green', href: hrefTo(paths.sales) },
    { digits: ['2'], label: t.variables, Icon: Variable, tone: 'pink', href: hrefTo(paths.variables) },
    { digits: ['3'], label: t.settings, Icon: Settings, tone: 'slate', href: hrefTo(paths.settings) },
  ])
</script>

<Screen>
  <!-- Above, because a small window does not show what is below the options. -->
  <ClockNotice />
  <BackupNotice />
  <ReviewNotice />
  <InvoiceNotice />
  <KeypadGrid {options} />
  <DatabaseStatus />
</Screen>
<UpdateToast />
