<script lang="ts">
  import type { Snippet } from 'svelte'
  import TitleBar from './TitleBar.svelte'

  type Props = {
    /** The home screen has none, and shows the logo. */
    title?: string
    /** Where Volver goes. The home screen has none. */
    backHref?: string
    /** What Volver does instead of going there, such as asking first. */
    onback?: () => void
    /** Whether the screen is for writing. */
    isForm?: boolean
    /** Whether a part of the screen scrolls, instead of all of it. */
    hasOwnScroll?: boolean
    /** The search of the screen, in the middle of the title bar. */
    search?: Snippet
    /** The main actions of the screen, for the title bar. */
    actions?: Snippet
    children: Snippet
  }

  let { title, backHref, onback, isForm, hasOwnScroll = false, search, actions, children }: Props = $props()
</script>

<!-- On paper there is neither a window nor something to scroll. -->
<div class="flex h-dvh flex-col print:block print:h-auto">
  <div class="contents print:hidden">
    <TitleBar {title} {backHref} {onback} {isForm} {search} {actions} />
  </div>
  <div class="min-h-0 flex-1 overflow-y-auto print:overflow-visible">
    <div class={['flex flex-col gap-5 p-6 print:block print:p-0', hasOwnScroll ? 'h-full' : 'min-h-full']}>
      {@render children()}
    </div>
  </div>
</div>
