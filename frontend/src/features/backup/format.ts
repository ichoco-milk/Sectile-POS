import { i18n } from '$shared/i18n/i18n.svelte'

export const formatSize = (bytes: number) =>
  new Intl.NumberFormat(i18n.language, { style: 'unit', unit: 'megabyte', maximumFractionDigits: 1 }).format(bytes / 1e6)
