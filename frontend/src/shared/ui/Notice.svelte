<script lang="ts" module>
  /** Those on the screen. The first one that arrived has the key, and keeps it whatever arrives later. */
  let shown = $state.raw<string[]>([])
</script>

<script lang="ts">
  import { untrack } from 'svelte'
  import Button from './Button.svelte'

  type Props = {
    text: string
    /** What the button says, which leads to where it is solved. */
    label: string
    href: string
    tone?: 'danger' | 'warning' | 'neutral'
  }

  let { text, label, href, tone = 'warning' }: Props = $props()

  const id = $props.id()
  const tones = { danger: 'text-danger', warning: 'text-warning', neutral: '' }

  $effect(() => {
    untrack(() => (shown = [...shown, id]))
    return () => (shown = shown.filter((other) => other !== id))
  })
</script>

<div class="flex items-center gap-4 rounded-xl bg-surface px-4 py-3 shadow-card">
  <p class={['flex-1 font-semibold', tones[tone]]}>{text}</p>
  <Button action={shown[0] === id ? 'solve' : undefined} {label} {href} />
</div>
