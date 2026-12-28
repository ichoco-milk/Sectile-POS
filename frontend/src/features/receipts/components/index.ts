import type { Definition } from './definition'
import { image } from './image'
import { items } from './items'
import { line } from './line'
import { notice } from './notice'
import { sale } from './sale'
import { space } from './space'
import { text } from './text'
import { title } from './title'
import { total } from './total'

/**
 * The types of components, in the order in which they are offered. The designs of the shops have these names, so one that
 * shipped is never renamed nor taken out.
 */
const definitions = {
  image,
  title,
  text,
  sale,
  items,
  total,
  line,
  space,
  notice,
} satisfies Record<string, Definition>

export type ComponentType = keyof typeof definitions

export const componentTypes = Object.keys(definitions) as ComponentType[]

/** Returns that of a type, or undefined if it is of a newer version. */
export const definitionOf = (type: string): Definition | undefined =>
  Object.hasOwn(definitions, type) ? definitions[type as ComponentType] : undefined
