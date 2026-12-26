<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import type { Key } from '$shared/keyboard/keys'

  let { keys }: { keys: Key[] } = $props()

  const text = $derived(keys.map((key) => i18n.t.keyboard.names[key] ?? key).join(' · '))
</script>

<!-- Hidden from screen readers, which get the keys from aria-keyshortcuts. -->
<kbd
  aria-hidden="true"
  class="rounded border border-current/40 px-1.5 py-0.5 font-sans text-xs leading-none font-semibold whitespace-nowrap"
>
  {text}
</kbd>
