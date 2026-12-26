<script lang="ts">
  import { Copy, Minus, Square, X } from '@lucide/svelte'
  import { appWindow } from '$shared/appWindow'
  import { i18n } from '$shared/i18n/i18n.svelte'

  const t = $derived(i18n.t.window)

  let isMaximized = $state(false)

  // Windows can also maximize it, with its shortcuts or by dragging it to the top.
  async function update() {
    isMaximized = await appWindow.isMaximized()
  }
  void update()

  const buttonClass = 'flex w-11 items-center justify-center hover:bg-line'
</script>

<svelte:window onresize={update} />

<!-- As in any window, the Tab key skips them. Alt+F4 closes it. -->
<div class="flex self-stretch">
  <button type="button" tabindex="-1" aria-label={t.minimize} class={buttonClass} onclick={appWindow.minimize}>
    <Minus size={18} aria-hidden="true" />
  </button>
  <button
    type="button"
    tabindex="-1"
    aria-label={isMaximized ? t.restore : t.maximize}
    class={buttonClass}
    onclick={appWindow.toggleMaximized}
  >
    {#if isMaximized}
      <Copy size={16} class="-scale-x-100" aria-hidden="true" />
    {:else}
      <Square size={15} aria-hidden="true" />
    {/if}
  </button>
  <button
    type="button"
    tabindex="-1"
    aria-label={t.close}
    class={[buttonClass, 'hover:bg-window-close hover:text-white']}
    onclick={appWindow.close}
  >
    <X size={20} aria-hidden="true" />
  </button>
</div>
