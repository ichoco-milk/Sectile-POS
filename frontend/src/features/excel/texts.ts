import type { ExcelProblem, ExcelWarning } from '$contract'
import { i18n } from '$shared/i18n/i18n.svelte'
import { formatMoney } from '$shared/money'

/** Says why a row is not imported. */
export function problemText({ code, text, formulaCode, row }: ExcelProblem): string {
  const { excel, variables } = i18n.t
  if (code === 'formula' && formulaCode) return excel.problems.formula(variables.formulaErrors[formulaCode](text))
  return excel.problems[code](text, row)
}

/** Says what to look at before importing a row. */
export const warningText = ({ code, text, cents }: ExcelWarning): string =>
  i18n.t.excel.warnings[code](code === 'other_price' ? formatMoney(cents) : text)
