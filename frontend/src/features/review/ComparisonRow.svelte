<script lang="ts" generics="T">
  import { Check } from '@lucide/svelte'
  import type { Snippet } from 'svelte'
  import type { Option } from '$contract'

  type Props = {
    label: string
    /** What each side says, or null if it says nothing. Without any, there is nothing to choose and no row. */
    options: (Option<T> | null)[]
    /** One more option, below those of the sides. */
    extra?: string
    /** The side that was chosen. That of the extra one comes after them. */
    chosen: number | undefined
    /** What the user should know to choose. */
    hint?: string
    error?: string
    /** Whether something else was chosen that makes this one not matter. */
    disabled?: boolean
    option: Snippet<[value: T, side: number]>
  }

  let { label, options, extra, chosen = $bindable(), hint, error, disabled = false, option }: Props = $props()

  const id = $props.id()
</script>

{#snippet cell(side: number, className: string, content: Snippet)}
  <label
    class={[
      'relative flex min-h-11 min-w-0 flex-col items-center justify-center rounded-md border border-field bg-surface px-7 py-2 text-center wrap-anywhere',
      'hover:border-ink has-checked:border-primary has-checked:ring-2 has-checked:ring-primary has-focus-visible:focus-ring',
      className,
    ]}
  >
    <!-- As large as the cell, because the arrows go to the nearest one. -->
    <input
      type="radio"
      name={id}
      value={side}
      bind:group={chosen}
      {disabled}
      class="peer absolute inset-0 cursor-pointer opacity-0"
    />
    <Check size={16} strokeWidth={3} aria-hidden="true" class="absolute top-2 right-2 text-accent opacity-0 peer-checked:opacity-100" />
    {@render content()}
  </label>
{/snippet}

{#if options.some(Boolean)}
  <div
    role="radiogroup"
    aria-labelledby="{id}-label"
    aria-invalid={error ? true : undefined}
    aria-describedby={error ? `${id}-error` : undefined}
    class={['col-span-full grid grid-cols-subgrid gap-y-2', disabled && 'opacity-50']}
  >
    <span id="{id}-label" class="self-center text-ink-muted">{label}</span>
    {#each options as said, side (side)}
      {#if said}
        {#snippet content()}{@render option(said.value, side)}{/snippet}
        {@render cell(side, '', content)}
      {:else}
        <span></span>
      {/if}
    {/each}
    {#if extra}
      {#snippet content()}{extra}{/snippet}
      {@render cell(options.length, 'col-start-2 -col-end-1', content)}
    {/if}
    {#if error}
      <p id="{id}-error" class="col-start-2 -col-end-1 text-sm font-semibold text-danger">{error}</p>
    {:else if hint}
      <p class="col-start-2 -col-end-1 text-sm text-ink-muted">{hint}</p>
    {/if}
  </div>
{/if}
