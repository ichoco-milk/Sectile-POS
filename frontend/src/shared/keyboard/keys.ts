export type Digit = '0' | '1' | '2' | '3' | '4' | '5' | '6' | '7' | '8' | '9'

/** Those that name an option or a field. 0 always goes back. */
export type PlaceDigit = Exclude<Digit, '0'>

export type ArrowKey = 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight'

/** F5 is left out because it reloads the page. */
type FunctionKey = 'F1' | 'F2' | 'F3' | 'F4' | 'F6' | 'F7' | 'F8' | 'F9' | 'F10'

export type Key = Digit | ArrowKey | FunctionKey | '+' | '-' | '*' | '/' | 'Enter' | 'Escape' | 'PageUp' | 'PageDown'

const KEY_CODES: Record<string, Key> = {
  ArrowUp: 'ArrowUp',
  ArrowDown: 'ArrowDown',
  ArrowLeft: 'ArrowLeft',
  ArrowRight: 'ArrowRight',
  Escape: 'Escape',
  PageUp: 'PageUp',
  PageDown: 'PageDown',
  F1: 'F1',
  F2: 'F2',
  F3: 'F3',
  F4: 'F4',
  F6: 'F6',
  F7: 'F7',
  F8: 'F8',
  F9: 'F9',
  F10: 'F10',
}

const DIGIT_CODE = /^(?:Digit|Numpad)([0-9])$/

/**
 * Returns the shortcut key that was pressed, if it was one. It looks at the physical
 * key, so that the numpad works with Num Lock off, and laptops can use the top row.
 * Plus and minus go by the character instead, since each layout has them elsewhere.
 * Enter is never returned: the browser already clicks the focused button with it.
 * The / is only that of the numpad, where it goes back even while writing. That of the
 * letters is part of the text.
 * With Ctrl only the digits of a place count, to reach another field while writing.
 */
export function pressedKey(event: KeyboardEvent): Key | undefined {
  if (event.altKey || event.metaKey) return undefined
  const digit = DIGIT_CODE.exec(event.code)?.[1] as Digit | undefined
  if (event.ctrlKey) return digit === '0' ? undefined : digit
  if (event.code === 'NumpadDivide') return '/'
  if (event.key === '+' || event.key === '-' || event.key === '*') return event.key
  return digit ?? KEY_CODES[event.code]
}

/** The arrow that a digit of the numpad is while Num Lock is off. */
export const numpadArrow = ({ code, key, ctrlKey }: KeyboardEvent): ArrowKey | undefined =>
  code.startsWith('Numpad') && key.startsWith('Arrow') && !ctrlKey ? (key as ArrowKey) : undefined

/** Whether the key goes back, for a field that has something of its own to close or to clear first. */
export const isBackKey = ({ code, key }: KeyboardEvent) => key === 'Escape' || code === 'NumpadDivide'

export const isWritable = (target: EventTarget | null) => target instanceof HTMLElement && target.matches(WRITABLE)

/** Whether the key writes a character while no field takes it. */
export function isLooseCharacter({ key, repeat, ctrlKey, altKey, metaKey, target }: KeyboardEvent): boolean {
  if (key.length !== 1 || repeat || ctrlKey || altKey || metaKey) return false
  return !isWritable(target)
}

const WRITABLE = 'input:not([type=checkbox], [type=radio]), textarea, select, [contenteditable]'

/** Whether a form field uses the key for itself, such as to write or to move the cursor. */
export function belongsToField(key: Key, target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement) || !target.matches('input, textarea, select, [contenteditable]')) return false
  if (target.matches('[type=checkbox]')) return false
  // It separates the parts of a date.
  if (key === '/') return target.matches('[type=date]')
  // Those where a * says nothing, as in an amount, leave it for the screen.
  if (key === '*' && target.matches('[data-leaves-quick]')) return false
  // In a single line, up and down have nothing to do. Those that are to choose from are side by side.
  if (key === 'ArrowUp' || key === 'ArrowDown') return !target.matches('input[type=text], input[type=radio]')
  if (key === 'ArrowLeft' || key === 'ArrowRight') return !isAtEdge(target, key)
  return key.length === 1 && !target.matches('[type=radio]')
}

/** Whether the cursor of a text is already as far as an arrow can take it. */
function isAtEdge(target: HTMLElement, key: 'ArrowLeft' | 'ArrowRight'): boolean {
  if (!(target instanceof HTMLInputElement) || target.type !== 'text') return false
  const edge = key === 'ArrowLeft' ? 0 : target.value.length
  return target.selectionStart === edge && target.selectionEnd === edge
}
