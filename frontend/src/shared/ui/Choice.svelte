<script lang="ts" generics="T extends string">
  import { actionKeys } from '$shared/keyboard/actions'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { register } from '$shared/keyboard/shortcuts'
  import { buttonClass } from './buttonClass'
  import KeyBadge from './KeyBadge.svelte'

  type Option = {
    value: T
    label: string
    /** Its place in a form, which chooses it. */
    digit?: PlaceDigit
  }

  type Props = {
    label: string
    options: Option[]
    value: T
    onchange?: () => void
    /** What it says of the key that goes on to the next option. Without it, there is none. */
    quickLabel?: string
    /** What the user should know to choose. */
    hint?: string
    error?: string
  }

  let { label, options, value = $bindable(), onchange, quickLabel, hint, error }: Props = $props()

  const name = $props.id()

  const quickShortcut = $derived(
    quickLabel !== undefined &&
      ((group: HTMLElement) =>
        register({ element: group, keys: actionKeys.quick, label: quickLabel, repeats: false, run: () => chooseNext(group) })),
  )

  function chooseNext(group: HTMLElement) {
    const inputs = [...group.querySelectorAll('input')]
    const next = inputs[(options.findIndex((option) => option.value === value) + 1) % inputs.length]
    next.focus()
    next.click()
  }

  const shortcut = ({ digit, label }: Option) =>
    digit &&
    ((input: HTMLInputElement) => {
      const run = () => {
        input.focus()
        input.click()
      }
      return register({ element: input, keys: [digit], label, repeats: false, run })
    })
</script>

<div
  role="radiogroup"
  aria-labelledby={name}
  aria-invalid={error ? true : undefined}
  aria-describedby={error ? `${name}-error` : undefined}
  class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2"
  {@attach quickShortcut}
>
  <span class="flex items-center gap-2 font-semibold">
    {#if quickLabel}<KeyBadge keys={actionKeys.quick} />{/if}
    <span id={name}>{label}</span>
  </span>
  <div class="flex flex-wrap gap-2">
    {#each options as option (option.value)}
      <label
        class={[
          buttonClass,
          'relative has-checked:border-primary has-checked:bg-primary has-checked:text-on-primary has-focus-visible:focus-ring',
        ]}
      >
        {#if option.digit}<KeyBadge keys={[option.digit]} />{/if}
        <!-- As large as the option, because the arrows go to the nearest one and the screen moves to show it. -->
        <input
          type="radio"
          class="absolute inset-0 cursor-pointer opacity-0"
          {name}
          value={option.value}
          bind:group={value}
          {onchange}
          {@attach shortcut(option)}
        />
        <span class="relative">{option.label}</span>
      </label>
    {/each}
  </div>
  {#if error}
    <p id="{name}-error" class="basis-full text-sm font-semibold text-danger">{error}</p>
  {:else if hint}
    <p class="basis-full text-sm text-ink-muted">{hint}</p>
  {/if}
</div>
