import type {
  ProductDecision,
  ProductDistinction,
  ProductJoin,
  ReviewResponse,
  VariableDecision,
  VariableInput,
  VariableJoin,
} from '$contract'
import { getJson, request } from '$shared/api/client'

export const getReview = () => getJson<ReviewResponse>('/api/review')

export async function settleProduct(id: string, decision: ProductDecision): Promise<void> {
  await request('POST', `/api/products/${id}/settle`, decision)
}

/** Makes two products one. */
export async function joinProducts(id: string, join: ProductJoin): Promise<void> {
  await request('POST', `/api/products/${id}/join`, join)
}

/** Says that two products are not the same one, so that nobody is asked again. */
export async function distinguishProducts(id: string, otherId: string): Promise<void> {
  const distinction: ProductDistinction = { otherId }
  await request('POST', `/api/products/${id}/distinct`, distinction)
}

/** Whose variables they are: those of this PC, or those that it would have after being linked with another one. */
export type VariablesPath = '/api/variables' | '/api/network/merge/variables'

export async function settleVariable(path: VariablesPath, id: string, decision: VariableDecision): Promise<void> {
  await request('POST', `${path}/${id}/settle`, decision)
}

/** Makes another variable one with this one, which stays as it is. */
export async function joinVariables(path: VariablesPath, id: string, join: VariableJoin): Promise<void> {
  await request('POST', `${path}/${id}/join`, join)
}

/** Gives a variable a name of its own, so that it is not taken for another one. */
export async function renameVariable(path: VariablesPath, id: string, revision: string, name: string): Promise<void> {
  const input: VariableInput = { revision, name, definition: null }
  await request('PUT', `${path}/${id}`, input)
}
