import type {
  BackupCopiesResponse,
  BackupCopy,
  BackupInput,
  BackupResponse,
  RepairResponse,
  RestoreInput,
  RestoreResponse,
} from '$contract'
import { getJson, request } from '$shared/api/client'
import { damage } from '$shared/api/damage.svelte'

/** A folder of another PC, or a drive that was sleeping, may take long to answer. */
const FOLDER_TIMEOUT_MS = 60_000

/** Enough to read a large copy from a slow drive, and to write another one before. */
const RESTORE_TIMEOUT_MS = 10 * 60_000

/** A disk that is failing tries many times to read each part. */
const REPAIR_TIMEOUT_MS = 60 * 60_000

export const getBackup = () => getJson<BackupResponse>('/api/backup')

/** Chooses where the copies go, and starts one. */
export async function setBackupFolder(folder: string): Promise<void> {
  const input: BackupInput = { folder }
  await request('PUT', '/api/backup', input, FOLDER_TIMEOUT_MS)
}

/** Returns the copies that a folder has, from newest to oldest. */
export async function getCopies(folder: string): Promise<BackupCopy[]> {
  const query = new URLSearchParams({ folder })
  return (await getJson<BackupCopiesResponse>(`/api/backup/copies?${query}`, FOLDER_TIMEOUT_MS)).copies
}

/** Puts the data of a copy in the place of that of this PC, and returns how many photos were not found. */
export async function restoreCopy(folder: string, name: string): Promise<number> {
  const input: RestoreInput = { folder, name }
  const response = await request('POST', '/api/backup/restore', input, RESTORE_TIMEOUT_MS)
  damage.forget()
  return ((await response.json()) as RestoreResponse).missingPhotos
}

/** Recovers what can still be read of the data of this PC, and returns what cannot. */
export async function repairData(): Promise<RepairResponse> {
  const response = await request('POST', '/api/backup/repair', undefined, REPAIR_TIMEOUT_MS)
  damage.forget()
  return response.json()
}
