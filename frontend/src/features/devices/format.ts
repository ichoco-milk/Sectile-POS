import type { DeviceInfo } from '$contract'
import { i18n } from '$shared/i18n/i18n.svelte'

const GIGABYTE = 1024 ** 3

/** Writes what a PC is, as in "Windows 11 Home 24H2 · Intel Core i5-9400F · 16 GB". */
export function formatInfo({ system, processor, memoryBytes }: DeviceInfo): string {
  // Windows keeps a part of the memory for itself, and does not count it.
  const memory = memoryBytes > 0 && `${Math.ceil(memoryBytes / GIGABYTE).toLocaleString(i18n.language)} GB`
  return [system, shortProcessor(processor), memory].filter(Boolean).join(' · ')
}

/** Leaves out of the name of a processor what tells nothing, as in "Intel(R) Core(TM) i5-9400F CPU @ 2.90GHz". */
const shortProcessor = (name: string) =>
  name
    .replace(/\((?:R|TM)\)/gi, '')
    .replace(/\s+(?:CPU\s*)?@.*$|\s+with Radeon.*$|\s+\S+-Core Processor$/i, '')
    .trim()

/** Tells two PCs with the same name apart. */
export const shortCode = (id: string) => id.slice(0, 4)
