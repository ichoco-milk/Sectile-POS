import { backup } from './backup'
import { common } from './common'
import { devices } from './devices'
import { errors } from './errors'
import { excel } from './excel'
import { home } from './home'
import { inventory } from './inventory'
import { invoices } from './invoices'
import { keyboard } from './keyboard'
import { logs } from './logs'
import { merge } from './merge'
import { payments } from './payments'
import { receipts } from './receipts'
import { review } from './review'
import { sales } from './sales'
import { settings } from './settings'
import { updates } from './updates'
import { variables } from './variables'
import { window } from './window'

// Spanish defines which texts exist; every other language must match its shape.
export const es = {
  backup,
  common,
  devices,
  errors,
  excel,
  home,
  inventory,
  invoices,
  keyboard,
  logs,
  merge,
  payments,
  receipts,
  review,
  sales,
  settings,
  updates,
  variables,
  window,
}

export type Messages = typeof es
