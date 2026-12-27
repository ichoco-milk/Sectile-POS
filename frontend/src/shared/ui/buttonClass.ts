const base = 'inline-flex items-center rounded-md font-semibold disabled:cursor-default disabled:opacity-50'

/** The look of a button, for the elements that share it without being one. */
export const buttonClass = `${base} gap-2 border border-line bg-surface px-3 py-2 hover:border-ink disabled:hover:border-line`

/** The one that the screen is for. */
export const primaryButtonClass = `${base} gap-2 bg-primary px-4 py-2 text-on-primary shadow-card not-disabled:hover:bg-primary-hover`

/** Without its text, which it shows on hover. In the smallest window they are narrower, so that those of a screen fit. */
export const iconButtonClass = `${base} group/tip relative min-h-11 min-w-11 max-md:min-w-9 justify-center gap-1.5 bg-surface p-2 not-disabled:hover:bg-line`
