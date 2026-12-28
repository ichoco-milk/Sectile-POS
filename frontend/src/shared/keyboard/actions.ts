import type { ArrowKey, Key } from './keys'

const ARROWS: ArrowKey[] = ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight']

/**
 * What the keys mean, for the whole app. Screens name the action and never the key, so
 * that the same key does the same everywhere.
 *
 * Digits follow what is printed on the numpad: 8 4 6 2 are arrows, 9 and 3 change page.
 * In a menu they choose an option instead, which is why it moves with `moveInMenu`.
 */
export const actionKeys = {
  add: ['+'],
  back: ['Escape', '0', '/'],
  /** Empties what is being written, after asking. */
  clear: ['F9'],
  copy: ['F3'],
  /** Takes what the screen has to Excel, or brings it. */
  excel: ['F10'],
  help: ['F1'],
  /** Explains the screen. */
  explain: ['F4'],
  /** To go back where digits are written, since 0 may be one of them. */
  leaveForm: ['Escape', '/'],
  move: [...ARROWS, '8', '4', '6', '2'],
  /** Left and right leave a field only from the edges of its text. */
  moveInForm: ARROWS,
  /** For a list whose left and right do something else. */
  moveInList: ['ArrowUp', 'ArrowDown', '8', '2'],
  moveInMenu: ARROWS,
  nextDay: ['ArrowRight', '6'],
  nextPage: ['PageDown', '3'],
  previousDay: ['ArrowLeft', '4'],
  previousPage: ['PageUp', '9'],
  /** What is done most often in a screen, apart from what Enter does. Its button always shows it. */
  quick: ['*'],
  refresh: ['F2'],
  /** What a newer version of the app brings. */
  seeChanges: ['F7'],
  remove: ['-'],
  search: ['F3'],
  /** Sells what is not in the inventory. */
  sellUnlisted: ['F2'],
  showDeleted: ['F8'],
  /** Leaves something for later, and goes to the next one. */
  skip: ['PageDown'],
  /** Opens what the home screen warns about. */
  solve: ['0'],
  /** Opens the list of a field, as in the rest of Windows. */
  showOptions: ['F4'],
  /** Installs a newer version of the app. */
  update: ['F6'],
  zoomIn: ['+'],
  zoomOut: ['-'],
} satisfies Record<string, Key[]>

export type Action = keyof typeof actionKeys

const DIRECTIONS: Partial<Record<Key, ArrowKey>> = {
  '8': 'ArrowUp',
  '2': 'ArrowDown',
  '4': 'ArrowLeft',
  '6': 'ArrowRight',
}

/** Returns the arrow that a key of `move` stands for. */
export const directionOf = (key: Key) => DIRECTIONS[key] ?? (key as ArrowKey)
