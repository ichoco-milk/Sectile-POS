import type { Variable } from '$contract'

export type Suggestion = { name: string; hint: string }

/** The name that is being written: from where it starts to where it ends in the text. */
export type Word = { start: number; end: number; text: string }

/** Returns the name that the cursor is on, which is empty if it is not on one. */
export function wordAt(text: string, cursor: number): Word {
  const before = /[\p{L}_][\p{L}\p{N}\p{M}_]*$/u.exec(text.slice(0, cursor))?.[0] ?? ''
  const after = before && (/^[\p{L}\p{N}\p{M}_]*/u.exec(text.slice(cursor))?.[0] ?? '')
  return { start: cursor - before.length, end: cursor + after.length, text: before + after }
}

/** Returns the names that contain the word, first those that start with it. */
export function suggestionsFor(word: string, variables: Variable[]): Suggestion[] {
  const written = plain(word)
  const position = ({ name }: Suggestion) => plain(name).indexOf(written)
  return variables
    .map(({ name, formula }) => ({ name, hint: formula }))
    .filter((suggestion) => position(suggestion) >= 0)
    .sort((a, b) => Number(position(a) > 0) - Number(position(b) > 0))
}

/** Writes a name in the place of a word. */
export function complete(text: string, word: Word, name: string): { text: string; cursor: number } {
  return { text: text.slice(0, word.start) + name + text.slice(word.end), cursor: word.start + name.length }
}

const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
