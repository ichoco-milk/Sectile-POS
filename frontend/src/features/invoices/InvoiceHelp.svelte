<script lang="ts">
  import { CircleQuestionMark, ExternalLink } from '@lucide/svelte'
  import { openPage } from '$shared/appWindow'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { scrollArea } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import Dialog from '$shared/ui/Dialog.svelte'

  /** Where anybody can check an invoice that has a CAE. That of the CAI is for those of a printing house. */
  const CHECK_PAGE = 'https://servicioscf.afip.gob.ar/publico/comprobantes/cae.aspx'

  const t = $derived(i18n.t.invoices.help)

  let dialog: Dialog
</script>

<Button iconOnly="right" Icon={CircleQuestionMark} action="explain" label={t.open} onclick={() => dialog.open()} />

<Dialog bind:this={dialog} title={t.title}>
  <div class="-mx-2 flex max-h-[60vh] flex-col gap-5 overflow-y-auto px-2" {@attach scrollArea(i18n.t.keyboard.move)}>
    {#each t.sections as { title, text = [], options = [] } (title)}
      <section class="flex flex-col gap-2">
        <h3 class="font-bold">{title}</h3>
        {#each text as paragraph (paragraph)}<p>{paragraph}</p>{/each}
        {#if options.length > 0}
          <dl class="flex flex-col gap-2">
            {#each options as [name, meaning] (name)}
              <div>
                <dt class="inline font-semibold">{name}:</dt>
                <dd class="inline">{meaning}</dd>
              </div>
            {/each}
          </dl>
        {/if}
      </section>
    {/each}
  </div>
  {#snippet actions()}
    <Button Icon={ExternalLink} label={t.check} onclick={() => openPage(CHECK_PAGE)} />
    <Button isDefault action="back" label={i18n.t.keyboard.close} onclick={() => dialog.close()} />
  {/snippet}
</Dialog>
