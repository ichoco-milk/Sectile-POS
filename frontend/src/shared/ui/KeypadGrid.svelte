<script lang="ts" module>
  import type { LucideIcon } from '@lucide/svelte'
  import type { PlaceDigit } from '$shared/keyboard/keys'

  export type KeypadOption = {
    /** Where it goes and what it answers to. Several digits of one row make it wider. */
    digits: PlaceDigit[]
    label: string
    /** The current value, for an option that changes one. */
    value?: string
    Icon: LucideIcon
    /** The color of its icon. */
    tone?: 'violet' | 'blue' | 'amber' | 'green' | 'pink' | 'slate'
    /** The main option of the menu. */
    primary?: boolean
    disabled?: boolean
    href?: string
    onclick?: () => void
  }
</script>

<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveFocus } from '$shared/keyboard/arrows'
  import KeypadTile from './KeypadTile.svelte'

  let { options }: { options: KeypadOption[] } = $props()

  // The numpad has 7 8 9 on top and 1 2 3 at the bottom.
  function placeOf(digits: KeypadOption['digits']) {
    const cells = digits.map((digit) => Number(digit) - 1)
    const columns = cells.map((cell) => (cell % 3) + 1)
    const row = 3 - Math.floor(cells[0] / 3)
    return `grid-row: ${row}; grid-column: ${Math.min(...columns)} / ${Math.max(...columns) + 1}`
  }
</script>

<!-- Always three columns, however narrow the window, so that it matches the numpad. -->
<main
  class="grid flex-1 grid-cols-3 grid-rows-[repeat(3,minmax(8rem,1fr))] gap-4"
  {@attach moveFocus('moveInMenu', i18n.t.keyboard.move)}
>
  {#each options as option (option.digits[0])}
    <div class="grid min-w-0" style={placeOf(option.digits)}>
      <KeypadTile {option} />
    </div>
  {/each}
</main>
