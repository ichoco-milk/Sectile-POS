<script lang="ts">
  import type { Component } from 'svelte'
  import { BackupScreen } from '$features/backup'
  import { DevicesScreen, PairingNotice, watchNetwork } from '$features/devices'
  import { ExcelScreen } from '$features/excel'
  import { HomeScreen } from '$features/home'
  import { DeletedProductsScreen, InventoryScreen, ProductScreen, SeparateScreen } from '$features/inventory'
  import { InvoiceScreen, InvoiceSettingsScreen, InvoicesScreen } from '$features/invoices'
  import { LogsScreen } from '$features/logs'
  import { MergeScreen } from '$features/merge'
  import { PaymentsScreen } from '$features/payments'
  import { ReceiptSettingsScreen } from '$features/receipts'
  import { ReviewScreen } from '$features/review'
  import { ReceiptScreen, SalesScreen, SaleScreen, SellScreen } from '$features/sales'
  import { SettingsScreen } from '$features/settings'
  import { VariablesScreen } from '$features/variables'
  import { hideKeys, showKeysOnControl } from '$shared/keyboard/keyHints'
  import { handleKeydown } from '$shared/keyboard/shortcuts'
  import { paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'

  const screens: Record<string, Component> = {
    [paths.sell]: SellScreen,
    [paths.sales]: SalesScreen,
    [paths.sale]: SaleScreen,
    [paths.receipt]: ReceiptScreen,
    [paths.invoices]: InvoicesScreen,
    [paths.invoice]: InvoiceScreen,
    [paths.invoiceSettings]: InvoiceSettingsScreen,
    [paths.payments]: PaymentsScreen,
    [paths.inventory]: InventoryScreen,
    [paths.product]: ProductScreen,
    [paths.separate]: SeparateScreen,
    [paths.excel]: ExcelScreen,
    [paths.deletedProducts]: DeletedProductsScreen,
    [paths.variables]: VariablesScreen,
    [paths.devices]: DevicesScreen,
    [paths.merge]: MergeScreen,
    [paths.review]: ReviewScreen,
    [paths.settings]: SettingsScreen,
    [paths.backup]: BackupScreen,
    [paths.receiptSettings]: ReceiptSettingsScreen,
    [paths.logs]: LogsScreen,
  }

  const Screen = $derived(screens[route.path] ?? HomeScreen)

  $effect(watchNetwork)
</script>

<svelte:window
  onkeydown={(event) => {
    showKeysOnControl(event)
    handleKeydown(event)
  }}
  onkeyup={hideKeys}
  onblur={hideKeys}
/>

<!-- Going from a product to another, or to the next pending one, opens a new screen, although it is the same component. -->
{#key route.path === paths.product && (route.params.get('product') ?? route.params.get('pending'))}
  <Screen />
{/key}
<PairingNotice />
