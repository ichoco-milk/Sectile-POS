<script lang="ts">
  import type { LucideIcon } from '@lucide/svelte'
  import { actionKeys, type Action } from '$shared/keyboard/actions'
  import type { Key, PlaceDigit } from '$shared/keyboard/keys'
  import { clickShortcut } from '$shared/keyboard/shortcuts'
  import { buttonClass, iconButtonClass, primaryButtonClass } from './buttonClass'
  import KeyBadge from './KeyBadge.svelte'

  type Props = {
    label: string
    Icon?: LucideIcon
    /**
     * Shows only the icon, and the label on hover. The value says from which of its sides
     * the label starts, so that it stays inside the window. For what is not costly to
     * confuse: what saves, charges or confirms has its text.
     */
    iconOnly?: 'left' | 'right'
    /** How many things wait behind an icon. The label has to say it too. */
    badge?: number
    /** The action that the screen is for. */
    primary?: boolean
    /** What it does, if that is a common action. Its keys click the button. */
    action?: Action
    /** Its place in a form or dialog, which also clicks it. */
    digit?: PlaceDigit
    /** The one that Enter accepts. It gets the focus when its dialog opens. */
    isDefault?: boolean
    /** The ID of the form that it submits, as Enter does from any of its fields. */
    submits?: string
    /** Renders a link instead of a button. */
    href?: string
    onclick?: () => void
    disabled?: boolean
    danger?: boolean
  }

  let {
    label,
    Icon,
    iconOnly,
    badge = 0,
    primary = false,
    action,
    digit,
    isDefault = false,
    submits,
    href,
    onclick,
    disabled = false,
    danger = false,
  }: Props = $props()

  const classes = $derived([
    iconOnly ? iconButtonClass : primary ? primaryButtonClass : buttonClass,
    danger && 'text-danger',
  ])
  const keys: Key[] = $derived([...(action ? actionKeys[action] : []), ...(digit ? [digit] : [])])
  const shortcut = $derived(keys.length > 0 && clickShortcut(keys, label))
  const shownKeys: Key[] = $derived(isDefault || submits ? ['Enter', ...(digit ? [digit] : [])] : keys)
</script>

{#snippet content()}
  {#if iconOnly}
    <!-- Its place in a form is always shown, like that of the fields. -->
    {#if digit}<KeyBadge keys={[digit]} />{/if}
    <Icon size={20} aria-hidden="true" />
    {#if badge > 0}
      <span
        aria-hidden="true"
        class="pointer-events-none absolute top-0.5 right-0.5 min-w-4.5 rounded-full bg-amber px-1 text-center text-xs leading-4.5 font-bold text-surface tabular-nums"
      >
        {badge > 99 ? '99+' : badge}
      </span>
    {/if}
    {#if action}
      <span
        class={[
          'pointer-events-none absolute top-full z-10 -mt-2 hidden rounded bg-ink text-surface shows-keys:flex',
          iconOnly === 'left' ? 'left-0' : 'left-1/2 -translate-x-1/2',
        ]}
        data-key-hint
      >
        <KeyBadge keys={shownKeys} />
      </span>
    {/if}
    <!-- Always there for screen readers. For the mouse it waits, so as not to follow it. -->
    <span
      class={[
        'pointer-events-none absolute top-full z-20 mt-1 flex items-center gap-2 rounded-md bg-ink px-2.5 py-1.5 text-sm whitespace-nowrap text-surface opacity-0 shadow-card',
        'group-hover/tip:opacity-100 group-hover/tip:delay-300 group-focus-visible/tip:opacity-100 shows-keys:opacity-0',
        iconOnly === 'left' ? 'left-0' : 'right-0',
      ]}
      data-tip
    >
      {label}
      {#if shownKeys.length > 0}<KeyBadge keys={shownKeys} />{/if}
    </span>
  {:else}
    {#if shownKeys.length > 0}<KeyBadge keys={shownKeys} />{/if}
    {#if Icon}<Icon size={20} aria-hidden="true" />{/if}
    <span>{label}</span>
  {/if}
{/snippet}

{#if href !== undefined && !disabled}
  <a {href} class={classes} data-default={isDefault || undefined} {@attach shortcut}>{@render content()}</a>
{:else}
  <button
    type={submits ? 'submit' : 'button'}
    form={submits}
    {onclick}
    {disabled}
    class={classes}
    data-default={isDefault || undefined}
    {@attach shortcut}
  >
    {@render content()}
  </button>
{/if}
