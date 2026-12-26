import type { Option } from '$contract'

/** Which side the user chose for each field. There is none for what nobody disputes, or is still to be chosen. */
export type Chosen<Field extends string> = Partial<Record<Field, number>>

type Side<Field extends string> = Record<Field, Option<unknown> | null>

/** Chooses what stays unless the user says another thing. */
export function chooseDefaults<Field extends string>(fields: readonly Field[], sides: Side<Field>[]): Chosen<Field> {
  const chosen: Chosen<Field> = {}
  for (const field of fields) {
    const side = sides.findIndex((side) => side[field]?.isDefault)
    if (side >= 0) chosen[field] = side
  }
  return chosen
}

/** Chooses all that a side says. */
export function chooseSide<Field extends string>(
  chosen: Chosen<Field>,
  fields: readonly Field[],
  sides: Side<Field>[],
  side: number,
) {
  for (const field of fields) {
    if (sides[side][field]) chosen[field] = side
  }
}

/** The options of a field, one for each side. */
export const optionsOf = <Field extends string, S extends Side<Field>>(sides: S[], field: Field): S[Field][] =>
  sides.map((side) => side[field])
