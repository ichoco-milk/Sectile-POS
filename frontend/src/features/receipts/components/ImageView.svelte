<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { alignClasses, type ViewProps } from './definition'

  let { options, images, isEditing }: ViewProps = $props()

  const widths: Record<string, string> = { small: 'w-1/3', medium: 'w-1/2', large: 'w-4/5' }
  const sides: Record<string, string> = { left: 'mr-auto object-left', center: 'mx-auto', right: 'ml-auto object-right' }
  const url = $derived(images[options.image])
</script>

{#if url}
  <img
    src={url}
    alt={i18n.t.receipts.image}
    draggable="false"
    class={['max-h-[40mm] object-contain grayscale', widths[options.size], sides[options.align]]}
  />
{:else if isEditing}
  <div class={['opacity-50 print:hidden', alignClasses[options.align]]}>
    <span class="inline-block border border-dashed border-current px-6 py-3">{i18n.t.receipts.componentNames.image}</span>
  </div>
{/if}
