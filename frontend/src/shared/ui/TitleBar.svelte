<script lang="ts">
  import { ArrowLeft } from '@lucide/svelte'
  import type { Snippet } from 'svelte'
  import { appWindow, hasAppWindow } from '$shared/appWindow'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from './Button.svelte'
  import Logo from './Logo.svelte'
  import ShortcutsHelp from './ShortcutsHelp.svelte'
  import WindowControls from './WindowControls.svelte'

  type Props = {
    title?: string
    backHref?: string
    onback?: () => void
    isForm?: boolean
    search?: Snippet
    actions?: Snippet
  }

  let { title, backHref, onback, isForm = false, search, actions }: Props = $props()

  // What Windows shows in the taskbar and with Alt+Tab.
  $effect(() => {
    const { appName } = i18n.t.common
    document.title = title ? `${title} - ${appName}` : appName
    if (hasAppWindow) void appWindow.setTitle(document.title)
  })

  // Changing screens removes the link that had the focus, so move it to the title:
  // keyboards continue from here and screen readers announce the new screen.
  const focus = (heading: HTMLElement) => {
    if (backHref !== undefined) heading.focus()
  }

  // What is not for dragging the window. A dialog may be inside, but it is not the bar.
  const CONTROLS = 'a, button, input, dialog'

  function ondblclick({ target }: MouseEvent) {
    if (hasAppWindow && target instanceof Element && !target.closest(CONTROLS)) void appWindow.toggleMaximized()
  }
</script>

<!-- Wails moves the window from where --wails-draggable is drag. The sides take the same
     room, so that the search stays in the middle while it fits. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  class="flex h-12 shrink-0 items-center gap-3 bg-surface pl-2 shadow-card [--wails-draggable:drag] [&_:is(a,button,input,dialog)]:[--wails-draggable:no-drag]"
  {ondblclick}
>
  <div class="flex min-w-max flex-1 items-center gap-1">
    {#if backHref !== undefined}
      <Button
        iconOnly="left"
        href={onback ? undefined : backHref}
        onclick={onback}
        action={isForm ? 'leaveForm' : 'back'}
        Icon={ArrowLeft}
        label={i18n.t.common.back}
      />
    {/if}
    <h1 class="px-2 whitespace-nowrap text-lg font-bold outline-none" tabindex="-1" {@attach focus}>
      {#if title}{title}{:else}<Logo />{/if}
    </h1>
  </div>
  {@render search?.()}
  <div class="flex flex-1 items-center justify-end gap-1 self-stretch">
    {@render actions?.()}
    <ShortcutsHelp />
    {#if hasAppWindow}<WindowControls />{:else}<span class="w-1"></span>{/if}
  </div>
</header>
