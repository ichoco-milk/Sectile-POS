import type { FormulaToken } from '$contract'

export type PaintedToken = FormulaToken & { start: number; end: number }

/**
 * Places the tokens of the last analysis over the text. The analysis arrives a moment
 * after each key, so what it does not cover yet is left plain.
 */
export function paint(tokens: FormulaToken[], text: string): PaintedToken[] {
  const painted: PaintedToken[] = []
  let start = 0
  for (const token of tokens) {
    if (!text.startsWith(token.text, start)) break
    painted.push({ ...token, start, end: start + token.text.length })
    start += token.text.length
  }
  if (start < text.length) {
    painted.push({ text: text.slice(start), kind: 'space', value: '', start, end: text.length })
  }
  return painted
}
