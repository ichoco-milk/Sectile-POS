import type { Key } from '$shared/keyboard/keys'

const names: Partial<Record<Key, string>> = {
  ArrowUp: '↑',
  ArrowDown: '↓',
  ArrowLeft: '←',
  ArrowRight: '→',
  '-': '−',
  Escape: 'Esc',
  PageUp: 'Re Pág',
  PageDown: 'Av Pág',
}

export const keyboard = {
  /** What is printed on the key. Those without a name here show their own. */
  names,
  shortcuts: 'Atajos',
  title: 'Atajos de esta pantalla',
  close: 'Cerrar',
  move: 'Moverse',
  /** While writing, a digit alone is part of the text. */
  placesHint: 'Ctrl + número: ir a ese campo.',
}
