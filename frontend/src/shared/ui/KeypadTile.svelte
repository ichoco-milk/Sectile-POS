<script lang="ts">
  import { clickShortcut } from '$shared/keyboard/shortcuts'
  import KeyBadge from './KeyBadge.svelte'
  import type { KeypadOption } from './KeypadGrid.svelte'

  let { option }: { option: KeypadOption } = $props()

  const { digits, label, value, Icon, tone, primary = false, disabled = false, href, onclick } = $derived(option)

  const tones = {
    violet: 'bg-violet/12 text-violet',
    blue: 'bg-blue/12 text-blue',
    amber: 'bg-amber/12 text-amber',
    green: 'bg-green/12 text-green',
    pink: 'bg-pink/12 text-pink',
    slate: 'bg-slate/12 text-slate',
  }

  const classes = $derived([
    'relative flex min-w-0 flex-col items-center justify-center rounded-xl p-4 text-center shadow-card disabled:cursor-default disabled:opacity-60',
    primary
      ? 'gap-4 bg-primary text-3xl sm:text-4xl font-bold text-on-primary not-disabled:hover:bg-primary-hover'
      : 'gap-3 bg-surface text-base sm:text-xl font-semibold not-disabled:hover:ring-2 not-disabled:hover:ring-accent',
  ])
  const shortcut = $derived(clickShortcut(digits, label))
</script>

{#snippet content()}
  <span class="absolute top-3 left-3 flex"><KeyBadge keys={digits} /></span>
  {#if primary}
    <Icon size={72} strokeWidth={1.75} aria-hidden="true" />
  {:else}
    <span class={['rounded-2xl p-3.5', tones[tone ?? 'slate']]}>
      <Icon size={36} strokeWidth={1.75} aria-hidden="true" />
    </span>
  {/if}
  <span>{label}</span>
  {#if value}
    <span class={['text-sm font-normal sm:text-base', !primary && 'text-ink-muted']}>{value}</span>
  {/if}
{/snippet}

{#if href !== undefined}
  <a {href} class={classes} {@attach shortcut}>{@render content()}</a>
{:else}
  <button type="button" {onclick} {disabled} class={classes} {@attach shortcut}>{@render content()}</button>
{/if}
