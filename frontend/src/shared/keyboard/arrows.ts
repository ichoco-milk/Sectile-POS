import { actionKeys, directionOf } from './actions'
import type { ArrowKey } from './keys'
import { focusField, register } from './shortcuts'

const SCROLL_STEP = 80

/**
 * Moves the focus between the buttons and links of a grid, following what the screen
 * shows, whatever the number of columns. It starts from the item marked with
 * aria-current or, without one, from the focused item. If there is neither, it enters
 * the grid.
 */
export const moveFocus = (action: 'move' | 'moveInList' | 'moveInMenu', label: string) => (grid: HTMLElement) =>
  register({
    element: grid,
    keys: actionKeys[action],
    label,
    repeats: true,
    run: (key) => nextItem(grid, directionOf(key))?.focus(),
  })

/** Moves the focus between the fields and buttons of a form, following what the screen shows. */
export const moveInForm = (label: string) => (form: HTMLFormElement) =>
  register({
    element: form,
    keys: actionKeys.moveInForm,
    label,
    repeats: true,
    run: (key) => {
      const controls = ([...form.elements] as HTMLElement[]).filter(
        (control) => control.matches('input, button') && control.checkVisibility(),
      )
      const current = controls.find((control) => control === document.activeElement)
      const next = current ? nearest(controls, current, directionOf(key)) : controls[0]
      if (next) focusField(next)
    },
  })

/** Moves the focus to the selected item, so that Enter opens it, or to the container if it has none. */
export const focusSelected = (container: HTMLElement) =>
  (container.querySelector<HTMLElement>('[aria-current=true]') ?? container).focus()

/**
 * Moves the focus to the first field of a form or, without any, to the button that Enter accepts. So the arrows and
 * Enter work from the start.
 */
export function focusFirst(form: HTMLElement) {
  const field = form.querySelector('input')
  // If it is one of some options, the chosen one.
  const chosen = field && form.querySelector<HTMLElement>(`input[name="${CSS.escape(field.name)}"]:checked`)
  const target = chosen ?? field ?? form.querySelector<HTMLElement>('button[type=submit], [data-default]')
  target?.focus()
}

/** Scrolls an area that has nothing to select. */
export const scrollArea = (label: string) => (area: HTMLElement) =>
  register({
    element: area,
    keys: actionKeys.move,
    label,
    repeats: true,
    run: (key) => {
      const direction = directionOf(key)
      if (direction === 'ArrowUp') area.scrollBy(0, -SCROLL_STEP)
      if (direction === 'ArrowDown') area.scrollBy(0, SCROLL_STEP)
    },
  })

function nextItem(grid: HTMLElement, direction: ArrowKey): HTMLElement | undefined {
  const items = [...grid.querySelectorAll<HTMLElement>('a, button:enabled:not([tabindex="-1"])')]
  const current =
    items.find((item) => item.ariaCurrent === 'true') ?? items.find((item) => item === document.activeElement)
  if (!current) return items[0]
  if (direction === 'ArrowLeft') return items[items.indexOf(current) - 1]
  if (direction === 'ArrowRight') return items[items.indexOf(current) + 1]

  const from = current.getBoundingClientRect()
  const sign = direction === 'ArrowDown' ? 1 : -1
  // The nearest row wins and, within it, the nearest column.
  return items
    .map((item) => {
      const to = item.getBoundingClientRect()
      return { item, rows: (to.top - from.top) * sign, columns: Math.abs(to.left - from.left) }
    })
    .filter(({ rows }) => rows > 1)
    .sort((a, b) => a.rows - b.rows || a.columns - b.columns)[0]?.item
}

/**
 * Returns the nearest control in a direction, however different their sizes are. Up and down
 * stay in the column. Left and right change column even if nothing is at the same height.
 */
function nearest(controls: HTMLElement[], current: HTMLElement, direction: ArrowKey): HTMLElement | undefined {
  const from = current.getBoundingClientRect()
  const isVertical = direction === 'ArrowUp' || direction === 'ArrowDown'
  return controls
    .map((control) => {
      const to = control.getBoundingClientRect()
      const ahead = {
        ArrowUp: from.top - to.bottom,
        ArrowDown: to.top - from.bottom,
        ArrowLeft: from.left - to.right,
        ArrowRight: to.left - from.right,
      }[direction]
      // How far it is to one side. Those that share a part of the way are not.
      const aside = isVertical
        ? Math.max(0, to.left - from.right, from.left - to.right)
        : Math.max(0, to.top - from.bottom, from.top - to.bottom)
      return { control, ahead, aside }
    })
    .filter(({ ahead, aside }) => ahead >= 0 && (!isVertical || aside === 0))
    .sort((a, b) => a.ahead + 3 * a.aside - (b.ahead + 3 * b.aside))[0]?.control
}
