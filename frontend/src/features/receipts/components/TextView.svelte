<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { alignClasses, sizeClasses, type ViewProps } from './definition'

  let { options, isEditing }: ViewProps = $props()

  const isEmpty = $derived(options.text.trim() === '')
</script>

<p
  class={[
    sizeClasses[options.size],
    alignClasses[options.align],
    options.weight === 'bold' && 'font-bold',
    isEmpty && 'opacity-50 print:hidden',
  ]}
>
  {isEmpty && isEditing ? i18n.t.receipts.componentNames.text : options.text}
</p>
