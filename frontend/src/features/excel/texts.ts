import type { ExcelProblem, ExcelWarning } from '$contract'
import { i18n } from '$shared/i18n/i18n.svelte'
import { formatMoney } from '$shared/money'

/** Says why a row is not imported. The file is that of the other row, if there are several. */
export function problemText({ code, text, formulaCode, row }: ExcelProblem, file?: string): string {
  const { excel, variables } = i18n.t
  if (code === 'formula' && formulaCode) return excel.problems.formula(variables.formulaErrors[formulaCode](text))
  if (code === 'repeated') return excel.problems.repeated(row, file)
  return excel.problems[code](text)
}

/** Says what to look at before importing a row. */
export const warningText = ({ code, text, cents }: ExcelWarning): string =>
  i18n.t.excel.warnings[code](code === 'other_price' ? formatMoney(cents) : text)
