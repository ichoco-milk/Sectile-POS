<script lang="ts">
  import { Palette, Printer } from '@lucide/svelte'
  import type { ReceiptSettings, Sale } from '$contract'
  import { getReceiptSettings, lacksName, Receipt } from '$features/receipts'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { route } from '$shared/routing/route.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ErrorMessage from '$shared/ui/ErrorMessage.svelte'
  import Screen from '$shared/ui/Screen.svelte'
  import { getSale } from './api'

  // Each receipt is a new screen, so what the address says is read once.
  const id = route.params.get('sale') ?? ''
  const day = route.params.get('day') ?? ''
  const page = route.params.get('page') ?? ''
  // Right after charging it, the next thing is another sale.
  const backHref = route.params.get('from') === 'sell' ? hrefTo(paths.sell) : hrefTo(paths.sale, { sale: id, day, page })

  const t = $derived(i18n.t.receipts)

  let sale = $state.raw<Sale>()
  let settings = $state.raw<ReceiptSettings>()
  let error = $state.raw<unknown>()

  async function load() {
    try {
      ;[sale, settings] = await Promise.all([getSale(id), getReceiptSettings()])
      error = undefined
    } catch (cause) {
      error = cause
    }
  }
  void load()
</script>

<Screen title={t.title} {backHref}>
  <main class="flex flex-col items-start gap-5 print:block">
    {#if error}
      <ErrorMessage {error} onretry={load} />
    {:else if !sale || !settings}
      <p class="text-ink-muted">{i18n.t.common.loading}</p>
    {:else}
      <div class="flex flex-wrap gap-3 print:hidden">
        <Button primary action="quick" Icon={Printer} label={t.print} onclick={() => window.print()} />
        <Button digit="5" Icon={Palette} label={t.changeDesign} href={hrefTo(paths.receiptSettings)} />
      </div>
      {#if lacksName(settings.design)}<p class="text-ink-muted print:hidden">{t.nameMissing}</p>{/if}
      <Receipt {sale} {settings} />
    {/if}
  </main>
</Screen>
