/** The rules of an alias, or the 22 digits of a CBU or CVU. They are those of internal/payments/payments.go. */
export const isAlias = (text: string) => /^([a-zA-Z0-9.-]{6,20}|[0-9]{22})$/.test(text)
