<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { alignClasses, type ViewProps } from './definition'

  let { options, isEditing }: ViewProps = $props()

  const sizes: Record<string, string> = { small: 'text-[1.15em]', medium: 'text-[1.35em]', large: 'text-[1.8em]' }
  const isEmpty = $derived(options.text.trim() === '')
</script>

<p
  class={[
    'leading-tight font-bold whitespace-pre-line',
    sizes[options.size],
    alignClasses[options.align],
    isEmpty && 'opacity-50 print:hidden',
  ]}
>
  {isEmpty && isEditing ? i18n.t.receipts.titlePlaceholder : options.text}
</p>
