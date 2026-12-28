import type { LucideIcon } from '@lucide/svelte'
import type { Component } from 'svelte'
import type { Sale } from '$contract'
import type { Messages } from '$shared/i18n/es'

type Texts = Messages['receipts']

type Label = (t: Texts) => string

/** What the user can change of a component. All of them are kept as texts. */
export type Field =
  | {
      kind: 'text'
      label: Label
      /** What it says until somebody changes it. */
      initial?: Label
      hint?: Label
      /** What is wrong if it is empty, in one that cannot be. */
      missing?: Label
    }
  | { kind: 'choice'; label: Label; options: { value: string; label: Label }[]; initial: string }
  /** It is the ID of the image. The backend looks for it in an option that is called image. */
  | { kind: 'image'; label: Label }

export type Options = Record<string, string>

export type ViewProps = {
  /** Has every field of the definition, with a value that is valid. */
  options: Options
  sale: Sale
  /** The data URLs of the images, by their ID. */
  images: Record<string, string>
  /** While somebody designs it, what is empty says what it would be. That is not printed. */
  isEditing: boolean
}

/**
 * A type of component. All that there is of it is in its two files, so adding one or changing it touches no other.
 *
 * The shops have designs with these fields. So one that shipped is never renamed nor given another meaning, and a value that
 * shipped is never taken out of a choice. A field that is new needs an initial value that leaves the old designs as they were.
 */
export type Definition = {
  name: Label
  Icon: LucideIcon
  fields: Record<string, Field>
  View: Component<ViewProps>
  /** It is once in every receipt, and cannot be taken out. The backend checks it too (internal/receipts). */
  isNeeded?: boolean
  /** Whether it has nothing to show, and then it takes no room. */
  isEmpty?: (options: Options, images: Record<string, string>) => boolean
}

export const sizeField: Field = {
  kind: 'choice',
  label: (t) => t.size,
  options: [
    { value: 'small', label: (t) => t.sizes.small },
    { value: 'medium', label: (t) => t.sizes.medium },
    { value: 'large', label: (t) => t.sizes.large },
  ],
  initial: 'medium',
}

export const alignField = (initial: 'left' | 'center'): Field => ({
  kind: 'choice',
  label: (t) => t.alignment,
  options: [
    { value: 'left', label: (t) => t.alignments.left },
    { value: 'center', label: (t) => t.alignments.center },
    { value: 'right', label: (t) => t.alignments.right },
  ],
  initial,
})

/** The size of a component, beside that of the whole receipt. */
export const sizeClasses: Options = { small: 'text-[0.85em]', medium: '', large: 'text-[1.35em]' }

export const alignClasses: Options = { left: '', center: 'text-center', right: 'text-right' }

/** Gives each field its value. What is missing, or cannot be, is as if nobody had changed it. */
export function readOptions({ fields }: Definition, saved: Record<string, unknown>, t: Texts): Options {
  return Object.fromEntries(
    Object.entries(fields).map(([key, field]) => {
      const value = saved[key]
      const text = typeof value === 'string' ? value : undefined
      if (field.kind === 'image') return [key, text ?? '']
      if (field.kind === 'choice') {
        return [key, field.options.some((option) => option.value === text) ? text! : field.initial]
      }
      const isMissing = text === undefined || (field.missing !== undefined && text.trim() === '')
      return [key, isMissing ? (field.initial?.(t) ?? '') : text]
    }),
  )
}
