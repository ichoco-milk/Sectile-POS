<script lang="ts">
  import type { ReceiptSettings, Sale } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Paper from '$shared/ui/Paper.svelte'
  import { definitionOf } from './components'
  import { readOptions } from './components/definition'

  type Props = {
    sale: Sale
    settings: ReceiptSettings
    /**
     * Runs when the user chooses a component with the mouse, while they design it. The list does the same with the keyboard.
     */
    onpick?: (id: string) => void
  }

  let { sale, settings, onpick }: Props = $props()

  const t = $derived(i18n.t.receipts)
  const isEditing = $derived(onpick !== undefined)

  const textSizes = { small: 'text-xs', medium: 'text-sm', large: 'text-base' }

  /** What there is to show. One of a newer version is left out. */
  const shown = $derived(
    settings.design.components.flatMap(({ id, type, options: saved }) => {
      const definition = definitionOf(type)
      if (!definition) return []
      const options = readOptions(definition, saved, t)
      return isEditing || !definition.isEmpty?.(options, settings.images) ? [{ id, type, options, View: definition.View }] : []
    }),
  )
</script>

<Paper label={t.title} widthMm={settings.design.paperWidthMm} class={textSizes[settings.design.textSize]}>
  <div class="flex flex-col gap-2">
    {#if sale.cancelledAt}<p class="border border-current p-1 text-center font-bold uppercase">{t.cancelled}</p>{/if}
    {#each shown as { id, type, options, View } (id)}
      <section
        role={onpick && 'presentation'}
        onclick={onpick && (() => onpick(id))}
        class={onpick && 'cursor-pointer outline-offset-4 outline-accent hover:outline-2 print:outline-none'}
        data-component={type}
      >
        <!-- If one fails, the others are still printed. The error goes to the log. -->
        <svelte:boundary onerror={(error) => window.reportError(error)}>
          <View {options} {sale} images={settings.images} {isEditing} />
          {#snippet failed()}{/snippet}
        </svelte:boundary>
      </section>
    {/each}
  </div>
</Paper>
