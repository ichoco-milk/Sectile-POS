<script lang="ts">
  import { Search } from '@lucide/svelte'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys } from '$shared/keyboard/actions'
  import { isBackKey } from '$shared/keyboard/keys'
  import { register } from '$shared/keyboard/shortcuts'
  import { boxClass } from './Field.svelte'
  import KeyBadge from './KeyBadge.svelte'

  type Props = {
    label: string
    value: string
    onsearch: (text: string) => void
    /** Takes the focus to the results. */
    onleave: () => void
  }

  let { label, value, onsearch, onleave }: Props = $props()

  const shortcut = (input: HTMLInputElement) =>
    register({ element: input, keys: actionKeys.search, label, repeats: false, run: () => input.select() })

  function onkeydown(event: KeyboardEvent) {
    // The rest of the arrows stay in the text.
    if (event.key.startsWith('Arrow') && event.key !== 'ArrowDown') return event.stopPropagation()
    if (isBackKey(event)) {
      // Without anything to clear, it does what it does in the rest of the screen.
      if (!value) return
      onsearch('')
    } else if (event.key !== 'Enter' && event.key !== 'ArrowDown') {
      return
    }
    // Otherwise the same key would also act on the results.
    event.preventDefault()
    event.stopPropagation()
    onleave()
  }
</script>

<label class={[boxClass, 'w-md min-w-20 shrink bg-canvas']}>
  <Search size={18} class="shrink-0 text-ink-muted" aria-hidden="true" />
  <input
    type="text"
    role="searchbox"
    aria-label={label}
    placeholder={i18n.t.common.search}
    autocomplete="off"
    spellcheck="false"
    maxlength={200}
    {value}
    oninput={({ currentTarget }) => onsearch(currentTarget.value)}
    {onkeydown}
    class="w-full min-w-0 bg-transparent py-1.5 outline-none"
    {@attach shortcut}
  />
  <KeyBadge keys={actionKeys.search} />
</label>
