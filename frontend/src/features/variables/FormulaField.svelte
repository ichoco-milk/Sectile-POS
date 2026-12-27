<script lang="ts">
  import { Variable as VariableIcon } from '@lucide/svelte'
  import { tick } from 'svelte'
  import type { FormulaAnalysis, Variable } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { actionKeys } from '$shared/keyboard/actions'
  import { isBackKey } from '$shared/keyboard/keys'
  import type { PlaceDigit } from '$shared/keyboard/keys'
  import { register } from '$shared/keyboard/shortcuts'
  import Field, { boxClass } from '$shared/ui/Field.svelte'
  import { complete, suggestionsFor, wordAt } from './completion'
  import { paint } from './paint'

  type Props = {
    label: string
    /** Its place in the form. */
    digit?: PlaceDigit
    value: string
    /** Those that can be used. */
    variables: Variable[]
    /** Explains the text. If it reads other state, a change to it analyzes again. */
    analyze: (text: string) => Promise<FormulaAnalysis>
    /** The last answer of analyze. */
    analysis?: FormulaAnalysis
    /** Help for writing it. */
    hint: string
    /** Shows what is wrong even if the user has not left the field yet. */
    showsError: boolean
  }

  let {
    label,
    digit,
    value = $bindable(),
    variables,
    analyze,
    analysis = $bindable(),
    hint,
    showsError,
  }: Props = $props()

  const t = $derived(i18n.t.variables)
  const id = $props.id()
  const listId = `${id}-list`
  const optionId = (index: number) => `${id}-option-${index}`

  let input: HTMLInputElement
  let layer: HTMLElement

  let focused = $state(false)
  let wasLeft = $state(false)
  let cursor = $state(0)
  let hovered = $state<number>()

  // The backend reads the formula, so that there is a single parser. A response that
  // arrives after a newer request is ignored.
  let lastRequest = 0
  $effect(() => {
    const request = ++lastRequest
    analyze(value).then(
      (response) => {
        if (request === lastRequest) analysis = response
      },
      () => {
        if (request === lastRequest) analysis = undefined
      },
    )
  })

  const tokens = $derived(paint(analysis?.tokens ?? [], value))
  const error = $derived.by(() => {
    const isShown = showsError || (wasLeft && !focused && value !== '')
    // What needs_cost asks for is in another field.
    if (!isShown || !analysis?.error || analysis.error.code === 'needs_cost') return undefined
    return t.formulaErrors[analysis.error.code](analysis.error.text)
  })

  // Suggestions: while a name is being written, or all of them on request.
  let list = $state<'closed' | 'writing' | 'browsing'>('closed')
  let active = $state(0)
  const word = $derived(wordAt(value, cursor))
  const suggestions = $derived(suggestionsFor(word.text, variables))
  const isComplete = $derived(suggestions.length === 1 && suggestions[0].name === word.text)
  const showsList = $derived(
    focused &&
      suggestions.length > 0 &&
      (list === 'browsing' || (list === 'writing' && word.text !== '' && !isComplete)),
  )

  /** Like a spelling checker, it waits until the word is written to call it wrong. */
  const isBeingWritten = (token: { start: number; end: number }) =>
    showsList && token.start === word.start && token.end === word.end

  // Of the name under the mouse or, without one, of that under the cursor.
  const explained = $derived.by(() => {
    const underCursor =
      focused && !showsList
        ? tokens.findIndex(({ kind, start, end }) => kind === 'variable' && start <= cursor && cursor <= end)
        : -1
    const index = hovered ?? underCursor
    const token = tokens.at(index)
    return index >= 0 && token?.kind === 'variable'
      ? { index, text: `${token.text} = ${token.value}` }
      : undefined
  })

  let explanationLeft = $state(0)
  $effect(() => {
    const token = explained && layer.children[explained.index]
    if (token instanceof HTMLElement) explanationLeft = Math.max(0, token.offsetLeft - layer.scrollLeft)
  })

  /** Follows the cursor and the scroll, which change without changing the text. */
  function follow() {
    cursor = input.selectionStart ?? value.length
    layer.scrollLeft = input.scrollLeft
  }

  function onwrite() {
    follow()
    hovered = undefined
    active = 0
    list = 'writing'
  }

  function onmousemove({ clientX }: MouseEvent) {
    const index = [...layer.children].findIndex((token) => {
      const { left, right } = token.getBoundingClientRect()
      return left <= clientX && clientX < right
    })
    hovered = index >= 0 ? index : undefined
  }

  async function choose(name: string) {
    const completed = complete(value, word, name)
    value = completed.text
    list = 'closed'
    await tick()
    input.setSelectionRange(completed.cursor, completed.cursor)
    follow()
  }

  function onkeydown(event: KeyboardEvent) {
    if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && showsList) {
      const step = event.key === 'ArrowDown' ? 1 : -1
      active = (active + step + suggestions.length) % suggestions.length
    } else if ((event.key === 'Enter' || (event.key === 'Tab' && !event.shiftKey)) && showsList) {
      // With nothing left to complete, the key does what it always does.
      if (suggestions[active].name === word.text) return
      void choose(suggestions[active].name)
    } else if (isBackKey(event) && showsList) {
      // Otherwise it would also leave the screen.
      event.stopPropagation()
      list = 'closed'
    } else {
      return
    }
    event.preventDefault()
  }

  /** Opens the list with all the variables, or closes it. */
  function browse() {
    input.focus()
    list = showsList ? 'closed' : 'browsing'
    active = 0
  }

  const browseShortcut = (element: HTMLElement) =>
    register({ element, keys: actionKeys.showOptions, label: t.title, repeats: false, run: browse })

  const keepInView = (option: HTMLElement) => option.scrollIntoView({ block: 'nearest' })
</script>

<Field {label} {digit} {error} {hint}>
  {#snippet control(props)}
    <span class={[boxClass, 'relative']}>
      <VariableIcon size={18} class="shrink-0 text-ink-muted" aria-hidden="true" />
      <!-- The text box is transparent, and this layer behind it shows the same text in
           colors. Both need the same font, and no kerning between the pieces. The names of
           variables are always in capitals, so what is written becomes capitals too. -->
      <span class="relative grid min-w-0 flex-1 [font-kerning:none]">
        <span
          bind:this={layer}
          aria-hidden="true"
          class="relative col-start-1 row-start-1 overflow-hidden py-2 whitespace-pre"
          >{#each tokens as token (token.start)}<span
              class={[
                token.kind === 'variable' && 'text-variable',
                (token.kind === 'invalid' || (token.kind === 'unknown' && !isBeingWritten(token))) &&
                  'text-danger underline decoration-wavy decoration-1 underline-offset-4',
                token.kind === 'operator' && 'text-ink-muted',
              ]}
              data-kind={token.kind}>{token.text}</span
            >{/each}</span
        >
        <input
          {...props}
          bind:this={input}
          type="text"
          role="combobox"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          maxlength={500}
          aria-autocomplete="list"
          aria-expanded={showsList}
          aria-controls={listId}
          aria-activedescendant={showsList ? optionId(active) : undefined}
          bind:value={() => value, (written) => (value = written.toUpperCase())}
          oninput={onwrite}
          onselectionchange={follow}
          onkeyup={follow}
          onclick={follow}
          onscroll={follow}
          onfocus={() => {
            focused = true
            follow()
          }}
          onblur={() => {
            focused = false
            wasLeft = true
            list = 'closed'
          }}
          {onmousemove}
          onmouseleave={() => (hovered = undefined)}
          {onkeydown}
          class="relative col-start-1 row-start-1 w-full min-w-0 bg-transparent py-2 text-transparent caret-ink outline-none"
          {@attach browseShortcut}
        />
        {#if explained}
          <span
            role="tooltip"
            style:left="{explanationLeft}px"
            class="pointer-events-none absolute bottom-full z-10 mb-1 max-w-full rounded bg-ink px-2 py-1 text-sm font-semibold text-surface wrap-anywhere"
          >
            {explained.text}
          </span>
        {/if}
      </span>
      <ul
        id={listId}
        role="listbox"
        aria-label={t.title}
        hidden={!showsList}
        class="absolute inset-x-0 top-full z-10 mt-2 max-h-56 overflow-y-auto rounded border border-line bg-raised py-1 shadow-lg"
      >
        {#each suggestions as { name, hint }, index (name)}
          <!-- The focus stays in the text box, which handles the keys. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id={optionId(index)}
            role="option"
            aria-selected={index === active}
            class="flex cursor-pointer justify-between gap-4 px-3 py-2 hover:bg-canvas aria-selected:bg-primary aria-selected:text-on-primary"
            onmousedown={(event) => event.preventDefault()}
            onclick={() => choose(name)}
            {@attach index === active && showsList && keepInView}
          >
            <span class="font-semibold">{name}</span>
            <span class="min-w-0 truncate opacity-80">{hint}</span>
          </li>
        {/each}
      </ul>
    </span>
  {/snippet}
</Field>
