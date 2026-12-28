export type NamePart = { text: string; matches: boolean }

/** As `searchable` in internal/products/search.go, so that it marks what the search found. */
export const searchable = (text: string) => text.normalize('NFD').replace(/\p{Mn}/gu, '').toLowerCase()

/** Splits a name into what matches some word of a search and what does not. */
export function highlight(name: string, search: string): NamePart[] {
  const characters = [...name]
  // Without accents a text can be shorter, so each letter remembers where it comes from.
  const letters = characters.flatMap((character, index) =>
    [...searchable(character)].map((letter) => ({ letter, index })),
  )
  const text = letters.map(({ letter }) => letter)
  const matching = new Set<number>()
  for (const word of searchable(search).split(/\s+/).filter(Boolean)) {
    const wanted = [...word]
    for (let start = 0; start + wanted.length <= text.length; start++) {
      if (wanted.every((letter, offset) => text[start + offset] === letter)) {
        wanted.forEach((_, offset) => matching.add(letters[start + offset].index))
      }
    }
  }

  const parts: NamePart[] = []
  characters.forEach((character, index) => {
    const matches = matching.has(index)
    const last = parts.at(-1)
    if (last?.matches === matches) last.text += character
    else parts.push({ text: character, matches })
  })
  return parts
}
