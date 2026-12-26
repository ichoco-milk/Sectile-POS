import type {
  FormulaAnalysis,
  Variable,
  VariableCreatedResponse,
  VariableInput,
  VariablesResponse,
} from '$contract'
import { getJson, request } from '$shared/api/client'

export async function getVariables(): Promise<Variable[]> {
  return (await getJson<VariablesResponse>('/api/variables')).variables
}

/** Creates a variable, or changes the one with that ID. It returns its ID. */
export async function saveVariable(id: string | undefined, input: VariableInput): Promise<string> {
  if (id !== undefined) {
    await request('PUT', `/api/variables/${id}`, input)
    return id
  }
  const response: VariableCreatedResponse = await (await request('POST', '/api/variables', input)).json()
  return response.id
}

export async function deleteVariable(id: string): Promise<void> {
  await request('DELETE', `/api/variables/${id}`)
}

/** Explains the formula of a variable. The ID is that of the variable, if it exists. */
export const analyzeVariable = (text: string, id = '') =>
  getJson<FormulaAnalysis>(`/api/formulas/variable?${new URLSearchParams({ text, id })}`)
