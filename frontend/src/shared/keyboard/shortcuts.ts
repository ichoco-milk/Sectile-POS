import { flushSync } from 'svelte'
import { belongsToField, isLooseCharacter, isWritable, numpadArrow, pressedKey, type Key, type PlaceDigit } from './keys'
import { SCAN_LENGTH, SCANNER_GAP_MS } from './scanner'

type Shortcut = {
  /** The shortcut works while this element is on the screen. */
  element: HTMLElement
  keys: Key[]
  /** What it does, for the list of shortcuts. */
  label: string
  /** Whether holding the key runs it again. */
  repeats: boolean
  run: (key: Key) => void
}

const active = new Set<Shortcut>()

/** Attaches keys to a button or link. Pressing one is the same as clicking it. */
export const clickShortcut = (keys: Key[], label: string) => (element: HTMLElement) =>
  register({ element, keys, label, repeats: false, run: () => element.click() })

/** Attaches the digit of its place to a field, which takes the focus. */
export const focusShortcut = (digit: PlaceDigit, label: string) => (element: HTMLElement) =>
  register({ element, keys: [digit], label, repeats: false, run: () => focusField(element) })

/** Moves the focus as Tab does: what was written gets selected, to replace it. */
export function focusField(element: HTMLElement) {
  element.focus()
  if (element instanceof HTMLInputElement) element.select()
}

/** Makes a shortcut available, and returns the function that takes it away. */
export function register(shortcut: Shortcut): () => void {
  active.add(shortcut)
  const keys = [...active].filter(({ element }) => element === shortcut.element).flatMap(({ keys }) => keys)
  shortcut.element.setAttribute('aria-keyshortcuts', keys.join(' '))
  // Later, because the screen that is closing may still hold the same keys.
  queueMicrotask(() => assertNoConflict(shortcut))
  return () => active.delete(shortcut)
}

// Out of a field, each digit of a scan would click a button, a - would ask to delete and the
// Enter at the end would confirm it. So each character waits for another one, and a scan does
// nothing. A screen that is for scanning listens with onScan.

/** The characters that are waiting. Undefined for those that no shortcut can have. */
let waiting: (Key | undefined)[] = []
let timer: number | undefined

function runWaiting() {
  window.clearTimeout(timer)
  const keys = waiting
  waiting = []
  if (keys.length >= SCAN_LENGTH) return
  for (const key of keys) {
    if (key) shortcutOf(key)?.run(key)
    // The next one may be for what this one has just opened.
    flushSync()
  }
}

/** When the last character was written in a field. */
let writtenAt = -Infinity

/** Whether a character of a field came as soon as those of a scanner. Then it is a part of a code. */
function isPartOfScan(event: KeyboardEvent): boolean {
  if (event.key.length !== 1) return false
  const isSoon = event.timeStamp - writtenAt < SCANNER_GAP_MS
  writtenAt = event.timeStamp
  return isSoon
}

/** Returns the key that was pressed. With Num Lock off, those of the numpad are arrows where they mean nothing else. */
function keyOf(event: KeyboardEvent): Key | undefined {
  const key = pressedKey(event)
  const arrow = numpadArrow(event)
  return arrow && (isWritable(event.target) || !key || !shortcutOf(key)) ? arrow : key
}

/** Handles every key press of the window. */
export function handleKeydown(event: KeyboardEvent) {
  // Otherwise one long press would open a dialog and also accept it.
  if (event.key === 'Enter' && event.repeat && !(event.target instanceof HTMLTextAreaElement)) {
    event.preventDefault()
    return
  }
  const isScan = isPartOfScan(event)
  // A field already used it, such as to move through its list.
  if (event.defaultPrevented) return
  const key = keyOf(event)
  if (isLooseCharacter(event)) {
    if (waiting.length > 0 || (key && shortcutOf(key))) event.preventDefault()
    waiting.push(key)
    window.clearTimeout(timer)
    timer = window.setTimeout(runWaiting, SCANNER_GAP_MS)
    return
  }
  if (event.key === 'Enter' && waiting.length > 0) {
    // The end of a scan. Nobody accepts this soon what a key has opened.
    event.preventDefault()
    runWaiting()
    return
  }
  if ((key === '/' || key === '*') && isScan) return
  if (!key || (!event.ctrlKey && belongsToField(key, event.target))) return
  runWaiting()
  const shortcut = shortcutOf(key)
  if (!shortcut) return
  event.preventDefault()
  if (!event.repeat || shortcut.repeats) shortcut.run(key)
}

/** Lists the shortcuts of the open screen, in the order in which it shows them. */
export function screenShortcuts(): Shortcut[] {
  return inScope(null).sort((a, b) =>
    a.element.compareDocumentPosition(b.element) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1,
  )
}

/** An open dialog has its own shortcuts, and blocks those of the screen behind it. */
const available = () => inScope(document.querySelector<HTMLDialogElement>('dialog:modal'))

const shortcutOf = (key: Key) => available().find(({ keys }) => keys.includes(key))

const inScope = (dialog: HTMLDialogElement | null) => [...active].filter((shortcut) => scopeOf(shortcut) === dialog)

const scopeOf = ({ element }: Shortcut) => element.closest('dialog')

function assertNoConflict(shortcut: Shortcut) {
  if (!active.has(shortcut)) return
  const other = inScope(scopeOf(shortcut)).find(
    (candidate) => candidate !== shortcut && candidate.keys.some((key) => shortcut.keys.includes(key)),
  )
  if (other) throw new Error(`"${shortcut.label}" and "${other.label}" share a key: ${shortcut.keys} / ${other.keys}`)
}
