import { ApiError } from '$shared/api/client'
import { i18n } from './i18n.svelte'

/** Explains an error to the user, in their language. */
export function errorText(error: unknown): string {
  const { errors } = i18n.t
  // A newer backend may send a code that this version does not know.
  return (error instanceof ApiError && errors[error.code]) || errors.internal
}
