<script lang="ts">
  import { Monitor } from '@lucide/svelte'
  import type { Snippet } from 'svelte'
  import type { DeviceInfo } from '$contract'
  import { formatInfo } from './format'

  type Props = {
    name: string
    info: DeviceInfo
    /** Whether it is connected now. */
    isOn: boolean
    /** What it does. Without it, nothing. */
    onopen?: () => void
    disabled?: boolean
    /** Below its name. */
    children: Snippet
    /** At its right. */
    aside?: Snippet
  }

  let { name, info, isOn, onopen, disabled = false, children, aside }: Props = $props()

  const classes = 'flex size-full items-center gap-4 rounded-xl bg-surface px-4 py-3 text-left shadow-card'
</script>

{#snippet content()}
  <span class={['relative rounded-xl p-2.5', isOn ? 'bg-green/12 text-green' : 'bg-slate/12 text-slate']}>
    <Monitor size={28} strokeWidth={1.75} aria-hidden="true" />
  </span>
  <span class="flex min-w-0 flex-1 flex-col">
    <span class="truncate text-lg font-semibold">{name}</span>
    <span class="text-sm text-ink-muted">{formatInfo(info)}</span>
    {@render children()}
  </span>
  {@render aside?.()}
{/snippet}

{#if onopen}
  <button
    type="button"
    onclick={onopen}
    {disabled}
    class={[classes, 'outline-none not-disabled:hover:ring-2 not-disabled:hover:ring-line focus:ring-4 focus:ring-focus']}
  >
    {@render content()}
  </button>
{:else}
  <div class={classes}>{@render content()}</div>
{/if}
