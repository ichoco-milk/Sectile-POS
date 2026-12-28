<script lang="ts">
  import { ArrowDown, ArrowUp, ChevronRight, Copy, GripVertical, Trash2 } from '@lucide/svelte'
  import { tick } from 'svelte'
  import type { ReceiptComponent } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import { definitionOf } from './components'
  import { readOptions } from './components/definition'
  import ComponentFields from './ComponentFields.svelte'
  import { isNeeded, MAX_COMPONENTS } from './design'

  type Props = {
    components: ReceiptComponent[]
    images: Record<string, string>
    /** The ID of the one that shows its fields. */
    open?: string
  }

  let { components = $bindable(), images = $bindable(), open = $bindable() }: Props = $props()

  const t = $derived(i18n.t.receipts)
  const listId = $props.id()

  let list: HTMLElement
  let dragged = $state<string>()

  const indexOf = (id: string) => components.findIndex((component) => component.id === id)

  const nameOf = ({ type }: ReceiptComponent) => definitionOf(type)?.name(t) ?? t.unknownComponent

  /** What it says, to tell it from the others of its type. */
  function textOf({ type, options }: ReceiptComponent) {
    const definition = definitionOf(type)
    return definition ? (readOptions(definition, options, t).text ?? '') : ''
  }

  function move(id: string, to: number) {
    const from = indexOf(id)
    if (to < 0 || to >= components.length || to === from) return
    const moved = components.toSpliced(from, 1)
    components = moved.toSpliced(to, 0, components[from])
  }

  /** Moves one with its buttons, which lose the focus when their row changes its place. */
  async function step(id: string, by: number) {
    const button = document.activeElement
    move(id, indexOf(id) + by)
    await tick()
    if (button instanceof HTMLElement) button.focus()
  }

  /** Brings one to where it is seen. */
  export async function reveal(id: string) {
    await tick()
    const row = list.children[indexOf(id)]
    row?.scrollIntoView({ block: 'nearest' })
    row?.querySelector<HTMLElement>('[aria-expanded]')?.focus({ preventScroll: true })
  }

  function duplicate(component: ReceiptComponent) {
    const copy = { ...$state.snapshot(component), id: crypto.randomUUID() }
    components = components.toSpliced(indexOf(component.id) + 1, 0, copy)
    open = copy.id
    void reveal(copy.id)
  }

  function remove(id: string) {
    const index = indexOf(id)
    components = components.toSpliced(index, 1)
    open = undefined
    // What every receipt needs is always left.
    void reveal(components[Math.min(index, components.length - 1)].id)
  }

  /**
   * The one that is dragged takes the place of the row where the pointer is, once it would be under the pointer there. The
   * rows have different heights, and otherwise the two would change places again and again.
   */
  function drag({ clientY }: PointerEvent) {
    if (!dragged) return
    const rows = [...list.children].map((row) => row.getBoundingClientRect())
    const over = rows.findIndex(({ top, bottom }) => clientY >= top && clientY < bottom)
    if (over < 0) return
    const from = indexOf(dragged)
    const { height } = rows[from]
    const fits = over > from ? clientY >= rows[over].bottom - height : clientY < rows[over].top + height
    if (fits) move(dragged, over)
  }

  const drop = () => (dragged = undefined)
</script>

<svelte:window onpointermove={drag} onpointerup={drop} onpointercancel={drop} />

<ul bind:this={list} aria-label={t.components} class="flex flex-col rounded-lg border border-line">
  {#each components as component, index (component.id)}
    {const { id } = $derived(component)}
    {const definition = $derived(definitionOf(component.type))}
    {const name = $derived(nameOf(component))}
    {const isOpen = $derived(open === id)}
    <li class={['not-first:border-t not-first:border-line', dragged === id && 'bg-selected']}>
      <div class="flex items-center gap-1 px-2 py-1">
        <!-- With the keyboard, the arrows do the same. In the smallest window they have the room of this. -->
        <span
          role="presentation"
          title={t.drag}
          class={['touch-none p-1 text-ink-muted max-md:hidden', dragged ? 'cursor-grabbing' : 'cursor-grab']}
          onpointerdown={(event) => {
            event.preventDefault()
            dragged = id
          }}
          data-handle
        >
          <GripVertical size={20} aria-hidden="true" />
        </span>
        <button
          type="button"
          class="flex min-h-11 min-w-0 flex-1 items-center gap-2 rounded-md px-1 text-left hover:bg-line"
          aria-expanded={isOpen}
          aria-controls={isOpen ? `${listId}-${id}` : undefined}
          onclick={() => (open = isOpen ? undefined : id)}
        >
          {#if definition}<definition.Icon size={18} class="shrink-0 text-ink-muted" aria-hidden="true" />{/if}
          <span class="flex min-w-0 flex-1 flex-col">
            <span class={[isOpen && 'font-semibold']}>{name}</span>
            {#if textOf(component)}<span class="truncate text-sm text-ink-muted">{textOf(component)}</span>{/if}
          </span>
          <ChevronRight
            size={18}
            class={['shrink-0 text-ink-muted max-md:hidden', isOpen && 'rotate-90']}
            aria-hidden="true"
          />
        </button>
        <Button iconOnly="right" Icon={ArrowUp} label={t.moveUp(name)} onclick={() => step(id, -1)} />
        <Button iconOnly="right" Icon={ArrowDown} label={t.moveDown(name)} onclick={() => step(id, 1)} />
      </div>
      {#if isOpen}
        <div id="{listId}-{id}" class="flex flex-col gap-3 px-3 pt-1 pb-4">
          {#if definition}
            <ComponentFields {definition} bind:component={components[index]} bind:images />
          {:else}
            <p class="text-sm text-ink-muted">{t.unknownExplanation}</p>
          {/if}
          {#if !isNeeded(component)}
            <div class="flex flex-wrap gap-2">
              {#if definition}
                <Button
                  Icon={Copy}
                  label={t.duplicate}
                  disabled={components.length >= MAX_COMPONENTS}
                  onclick={() => duplicate(component)}
                />
              {/if}
              <Button danger Icon={Trash2} label={t.remove} onclick={() => remove(id)} />
            </div>
          {/if}
        </div>
      {/if}
    </li>
  {/each}
</ul>
